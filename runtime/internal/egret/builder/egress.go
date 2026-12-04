package builder

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"
	"syscall"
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

// egress makes the build's internal network, with no route out, checks that nothing on the host answers on it before
// any source goes in (see hostreach below), and starts the egress proxy on it: the connector
// image on the default bridge, under the same VM-class runtime as the build, attached to the internal network under
// the alias proxy. It keeps the proxy's address
// on that network: a sandbox under gVisor cannot use the engine's DNS server, so the builder is told the address in
// its /etc/hosts, and the proxy is told the registry's addresses in its own. A proxy with no address there fails the
// build.
func (b *Builder) egress(ctx context.Context, run *sandboxRun) error {
	if err := b.docker.CreateNetwork(ctx, engine.Network{Name: run.name, Internal: true}); err != nil {
		return err
	}
	if err := probeHost(ctx, b, run.name); err != nil {
		return err
	}
	id, err := b.docker.Create(ctx, engine.Sandbox{
		Name: run.name + "-proxy", Image: b.cfg.ProxyImage, Runtime: b.cfg.Runtime, User: proxyUser,
		Cmd:      []string{"builder-proxy"},
		Env:      []string{"BAORI_BUILDER_REGISTRY=" + b.cfg.Registry, "BAORI_BUILDER_BUILD=" + run.name},
		NanoCPUs: 500_000_000, Memory: 128 * mib, Pids: 64,
		Network: "bridge", Hosts: b.registryHosts(ctx), Labels: map[string]string{"baori.build": run.name},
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
// have no network; the probe has no scratch and no canary either. npm is told not to ask the registry for a newer npm:
// that is no package of the build, and the proxy would count its answer, or its failure, against the build.
func (b *Builder) sandbox(name, volume string, marks canaries, mode string) engine.Sandbox {
	env := make([]string, 0, len(b.cfg.EnvNames)+15)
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
			"REQUESTS_CA_BUNDLE="+caPath, "SSL_CERT_FILE="+caPath, "npm_config_update_notifier=false")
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

// The host's own ports a build must not reach: the connector and the daemon's two TCP ports, on each gateway address
// of the build network and under the name the engine gives the host. Each is asked for probeWait.
const (
	hostGatewayName = "host.docker.internal"
	probeWait       = 3 * time.Second
	probeRun        = 30 * time.Second
)

var hostPorts = []string{"8444", "2375", "2376"} //nolint:gochecknoglobals // a fixed list, never changed

// Dialer is one try to reach an address from the build network: nil when a connection completed, an error of a
// refused or unanswered connection when nothing answers, and any other error when the try could not run or finish.
type Dialer func(ctx context.Context, address string) error

// probeHost is the check that runs on the new build network before any source goes in. Tests replace it.
//
//nolint:gochecknoglobals // the one seam a test replaces; no code changes it
var probeHost = func(ctx context.Context, b *Builder, network string) error {
	gateways, err := b.docker.Gateways(ctx, network)
	if err != nil || len(gateways) == 0 {
		return failed(CodeHostReachable)
	}
	targets := hostTargets(gateways)
	dial, err := b.sandboxDialer(ctx, network, targets)
	if err != nil {
		return failed(CodeHostReachable)
	}
	return refuseReachable(ctx, targets, dial)
}

// hostTargets is every gateway address and the host-gateway name with each host port.
func hostTargets(gateways []string) []string {
	var targets []string
	for _, host := range append(slices.Clone(gateways), hostGatewayName) {
		for _, port := range hostPorts {
			targets = append(targets, net.JoinHostPort(host, port))
		}
	}
	return targets
}

// refuseReachable dials every target and fails closed: a target that answers refuses the build, and so does a try
// that cannot run or finish. Only a refused connection or no answer within probeWait lets the build go on.
func refuseReachable(ctx context.Context, targets []string, dial Dialer) error {
	for _, target := range targets {
		one, stop := context.WithTimeout(ctx, probeWait)
		err := dial(one, target)
		stop()
		if err == nil || ctx.Err() != nil || !notAnswering(err) {
			return &Failure{Code: CodeHostReachable, Host: target}
		}
	}
	return nil
}

func notAnswering(err error) bool {
	var timed net.Error
	return errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, os.ErrDeadlineExceeded) || (errors.As(err, &timed) && timed.Timeout())
}

// probeScript connects to each address:port it is given and prints "address:port answered|refused|timeout". An
// address that cannot be reached or named is refused; any other failure prints error, which fails the build.
const probeScript = `const net=require('net');
Promise.all(process.argv.slice(1).map(t=>new Promise(done=>{
const i=t.lastIndexOf(':');
const s=net.connect({host:t.slice(0,i).replace(/^\[|\]$/g,''),port:Number(t.slice(i+1))});
const say=w=>{console.log(t+' '+w);s.destroy();done()};
s.setTimeout(2500);
s.on('connect',()=>say('answered'));
s.on('timeout',()=>say('timeout'));
const no=['ECONNREFUSED','ENETUNREACH','EHOSTUNREACH','ENOTFOUND','EAI_AGAIN'];
s.on('error',e=>say(no.includes(e.code)?'refused':'error'));
})))`

// sandboxDialer runs one short container under the build's runtime on the build network, which tries every target
// and prints what it found, and answers dials from that. A container that cannot run, or that leaves a target
// unreported, is an error.
func (b *Builder) sandboxDialer(ctx context.Context, network string, targets []string) (Dialer, error) {
	box := b.sandbox(network+"-reach", "", canaries{}, "probe")
	box.Network, box.Cmd = network, append([]string{"node", "-e", probeScript}, targets...)
	ctx, stop := context.WithTimeout(ctx, probeRun)
	defer stop()
	id, err := b.docker.Create(ctx, box)
	if err != nil {
		return nil, err
	}
	defer func() { _ = b.docker.Remove(context.WithoutCancel(ctx), id) }()
	if err := b.docker.Start(ctx, id); err != nil {
		return nil, err
	}
	if exit, err := b.docker.Wait(ctx, id); err != nil || exit != 0 {
		return nil, errors.Join(err, errors.New("the host reach probe did not finish"))
	}
	logs, err := b.docker.Logs(ctx, id)
	if err != nil {
		return nil, err
	}
	return dialerOver(string(logs), targets)
}

// dialerOver reads the probe's output into a Dialer; a target the output does not report is an error.
func dialerOver(logs string, targets []string) (Dialer, error) {
	found := map[string]string{}
	for _, line := range strings.Split(logs, "\n") {
		if target, word, ok := strings.Cut(strings.TrimSpace(line), " "); ok {
			found[target] = word
		}
	}
	for _, target := range targets {
		if found[target] == "" {
			return nil, errors.New("the host reach probe left " + target + " unreported")
		}
	}
	return func(_ context.Context, target string) error {
		switch found[target] {
		case "answered":
			return nil
		case "refused":
			return syscall.ECONNREFUSED
		case "timeout":
			return os.ErrDeadlineExceeded
		}
		return errors.New("the host reach probe could not try " + target)
	}, nil
}
