package builder

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/builder/egressproxy"
	"github.com/baori-ai/baori/runtime/internal/egret/engine"
)

// The builder container's user and the proxy container's user.
const (
	builderUser = "2000:2000"
	builderUID  = 2000
	proxyUser   = "65532:65532"
)

// caPath is the build's CA certificate in the scratch, which npm and pip are told to trust.
const caPath = buildDir + "/" + egressproxy.TrustFile

// egress makes the build's internal network, with no route out, and starts the egress proxy on it: the connector
// image on the default bridge, under the same VM-class runtime as the build, attached to the internal network under
// the alias proxy. It keeps the proxy's address
// on that network: a sandbox under gVisor cannot use the engine's DNS server, so the builder is told the address in
// its /etc/hosts. A proxy with no address there fails the build.
func (b *Builder) egress(ctx context.Context, run *sandboxRun) error {
	if err := b.docker.CreateNetwork(ctx, engine.Network{Name: run.name, Internal: true}); err != nil {
		return err
	}
	id, err := b.docker.Create(ctx, engine.Sandbox{
		Name: run.name + "-proxy", Image: b.cfg.ProxyImage, Runtime: b.cfg.Runtime, User: proxyUser,
		Cmd:      []string{"builder-proxy"},
		Env:      []string{"BAORI_BUILDER_REGISTRY=" + b.cfg.Registry, "BAORI_BUILDER_BUILD=" + run.name},
		NanoCPUs: 500_000_000, Memory: 128 * mib, Pids: 64,
		Network: "bridge", Labels: map[string]string{"baori.build": run.name},
	})
	if err != nil {
		return err
	}
	run.proxy = id
	if err := b.docker.Connect(ctx, run.name, id, "proxy"); err != nil {
		return err
	}
	if err := b.docker.Start(ctx, id); err != nil {
		return err
	}
	address, err := b.docker.Address(ctx, id, run.name)
	if err != nil {
		return err
	}
	if address == "" {
		return failed(CodeFailed)
	}
	run.proxyAt = address
	return nil
}

// sandbox is the builder container: the VM-class runtime, user 2000, the quotas, the scratch at /build, and an
// environment of a canary for every BAORI_* name, the floor of free space on the engine's disk and, for a build, the
// proxy alone and the build's CA certificate as the only one npm and pip trust. A verify run and the runtime probe
// have no network; the probe has no scratch and no canary either.
func (b *Builder) sandbox(name, volume string, marks canaries, mode string) engine.Sandbox {
	env := make([]string, 0, len(b.cfg.EnvNames)+14)
	for _, key := range b.cfg.EnvNames {
		if mode != "probe" {
			env = append(env, key+"="+marks.env)
		}
	}
	env = append(env, "HOME="+buildDir+"/home", "npm_config_cache="+buildDir+"/cache",
		"BUILDER_MIN_FREE="+strconv.FormatInt(b.cfg.MinFree, 10))
	network := "none"
	if mode == "build" {
		proxy := "http://proxy:" + egressproxy.ProxyPort
		env = append(env, "HTTPS_PROXY="+proxy, "HTTP_PROXY="+proxy, "npm_config_https_proxy="+proxy,
			"npm_config_proxy="+proxy, "npm_config_registry=https://"+strings.TrimSuffix(b.cfg.Registry, ":443")+"/",
			"npm_config_cafile="+caPath, "NODE_EXTRA_CA_CERTS="+caPath, "PIP_CERT="+caPath,
			"REQUESTS_CA_BUNDLE="+caPath, "SSL_CERT_FILE="+caPath)
		network = name
	}
	return engine.Sandbox{
		Name: name, Image: b.cfg.Image, Runtime: b.cfg.Runtime, User: builderUser,
		Cmd: []string{"node", "/opt/builder/builder.mjs", mode}, Env: env, NanoCPUs: b.cfg.NanoCPUs,
		Memory: b.cfg.Memory, Pids: b.cfg.Pids, Network: network, Volume: volume, Target: buildDir,
		Labels: map[string]string{"baori.build": name},
	}
}

// trustBuildCA reads the CA certificate the build's proxy made in memory and published in its log, and puts it in the
// scratch of the created builder container, owned by the build's user, where npm and pip are told to trust it. The
// CA's key never leaves the proxy; a proxy that publishes no CA in time fails the build.
func (b *Builder) trustBuildCA(ctx context.Context, run *sandboxRun) error {
	cert, err := egressproxy.WaitCA(ctx, func(ctx context.Context) ([]byte, error) {
		return b.docker.Logs(ctx, run.proxy)
	})
	if errors.Is(err, egressproxy.ErrNoCA) {
		return failed(CodeFailed)
	}
	if err != nil {
		return err
	}
	return b.docker.PutArchive(ctx, run.builder, buildDir, bytes.NewReader(egressproxy.TrustArchive(cert, builderUID)))
}

// putSource streams the source archive and the planted secret into the scratch of a created container, owned by the
// build's user.
func (b *Builder) putSource(ctx context.Context, container, secret, source string) error {
	size, err := b.sourceSize(source)
	if err != nil {
		return err
	}
	archive, err := b.sources.Open(source)
	if err != nil {
		return failed(CodeFailed)
	}
	defer func() { _ = archive.Close() }()
	reader, writer := io.Pipe()
	written := make(chan error, 1)
	go func() {
		err := writeScratch(writer, secret, archive, size)
		_ = writer.CloseWithError(err)
		written <- err
	}()
	put := b.docker.PutArchive(ctx, container, buildDir, reader)
	_ = reader.Close()
	if err := <-written; err != nil {
		return failed(CodeFailed)
	}
	return put
}

func (b *Builder) sourceSize(source string) (int64, error) {
	entries, err := b.sources.List()
	if err != nil {
		return 0, err
	}
	for _, entry := range entries {
		if entry.Digest == source {
			return entry.SizeBytes, nil
		}
	}
	return 0, failed(CodeFailed)
}

// writeScratch writes the scratch tar: .canary/secret with the secret canary and source.tar.zst with the archive.
func writeScratch(out io.Writer, secret string, archive io.Reader, size int64) error {
	tw := tar.NewWriter(out)
	at := time.Unix(0, 0)
	entries := []tar.Header{
		{Name: ".canary/", Typeflag: tar.TypeDir, Mode: 0o500},
		{Name: ".canary/secret", Typeflag: tar.TypeReg, Mode: 0o400, Size: int64(len(secret))},
		{Name: "source.tar.zst", Typeflag: tar.TypeReg, Mode: 0o400, Size: size},
	}
	bodies := []io.Reader{nil, strings.NewReader(secret), archive}
	for i := range entries {
		header := entries[i]
		header.Uid, header.Gid, header.ModTime = builderUID, builderUID, at
		if err := tw.WriteHeader(&header); err != nil {
			return err
		}
		if bodies[i] == nil {
			continue
		}
		if _, err := io.CopyN(tw, bodies[i], header.Size); err != nil {
			return err
		}
	}
	return tw.Close()
}
