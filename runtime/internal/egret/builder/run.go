package builder

import (
	"context"
	"errors"
	"net"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/builder/egressproxy"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/engine"
)

// The paths inside the builder container.
const (
	buildDir   = "/build"
	outputPath = "/build/src/.baori"
	cleanupFor = 2 * time.Minute
)

// The exit code builder.mjs ends with when the engine's disk, where the scratch lives, has less free than the floor.
const exitDiskLow = 75

// sandboxRun is one build's names, canaries, container ids, the proxy's address on the build's network, and the code
// of the scratch watch that stopped it, if one did.
type sandboxRun struct {
	name    string
	proxy   string
	proxyAt string
	builder string
	marks   canaries
	stopped atomic.Pointer[string]
}

// scratchName is the name of the scratch, network and containers of a release's build.
func scratchName(release string) string {
	return "baori-build-" + strings.TrimPrefix(release, "sha256:")[:16]
}

// sandboxed runs one build in its own sandbox: a scratch volume, an internal network with the egress proxy, and the
// builder container, the whole of it within the time limit. It always removes the containers, the network and the
// scratch: nothing a build wrote outlives it but the image.
func (b *Builder) sandboxed(ctx context.Context, release, source string) (chain.BuildResult, error) {
	marks, err := newCanaries()
	if err != nil {
		return chain.BuildResult{}, err
	}
	run := &sandboxRun{name: scratchName(release), marks: marks}
	limited, cancel := context.WithTimeout(ctx, b.cfg.Timeout)
	defer cancel()
	cleanup, stop := context.WithTimeout(context.WithoutCancel(ctx), cleanupFor)
	defer stop()
	defer func() {
		b.removeRun(cleanup, run)
		_ = b.docker.RemoveVolume(cleanup, run.name)
	}()
	result, err := b.buildIn(limited, run, release, source)
	if errors.Is(limited.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
		return chain.BuildResult{}, failed(CodeTimeout)
	}
	return result, err
}

func (b *Builder) buildIn(ctx context.Context, run *sandboxRun, release, source string) (chain.BuildResult, error) {
	b.removeRun(ctx, run)
	if err := b.landed(ctx, run.name); err != nil {
		return chain.BuildResult{}, err
	}
	if err := b.prepare(ctx, run, source); err != nil {
		return chain.BuildResult{}, err
	}
	if err := b.runSandbox(ctx, run); err != nil {
		return chain.BuildResult{}, err
	}
	files, err := b.output(ctx, run)
	if err != nil {
		return chain.BuildResult{}, err
	}
	b.keepUnpacked(ctx, run, release)
	image, err := b.docker.BuildImage(ctx, engine.ImageBuild{Context: imageContext(b.cfg, files)})
	if err != nil {
		return chain.BuildResult{}, failed(CodeFailed)
	}
	return chain.BuildResult{Image: image}, nil
}

// landed runs a probe container on the sandbox runtime, with no network and no scratch, and refuses with
// builder-sandbox-missing unless it ran on a kernel other than the engine's own: gVisor and Kata each give their
// sandbox its own kernel, and a runtime entry that points at runc gives the host's. The probe runs builder.mjs alone,
// before any of the build's code.
func (b *Builder) landed(ctx context.Context, name string) error {
	info, err := b.docker.Info(ctx)
	if err != nil {
		return failed(CodeSandboxMissing)
	}
	probe := name + "-probe"
	_ = b.docker.Remove(ctx, probe)
	defer func() { _ = b.docker.Remove(context.WithoutCancel(ctx), probe) }()
	box := b.sandbox(probe, "", canaries{}, "probe")
	id, err := b.docker.Create(ctx, box)
	if err != nil {
		return err
	}
	if err := b.docker.Start(ctx, id); err != nil {
		return err
	}
	exit, err := b.docker.Wait(ctx, id)
	if err != nil {
		return err
	}
	logs, err := b.docker.Logs(ctx, id)
	kernel := strings.TrimSpace(string(logs))
	if err != nil || exit != 0 || kernel == "" || kernel == strings.TrimSpace(info.KernelVersion) {
		return failed(CodeSandboxMissing)
	}
	return nil
}

// prepare makes the scratch volume, the egress and the builder container, and puts the source archive and the
// planted secret into the scratch.
func (b *Builder) prepare(ctx context.Context, run *sandboxRun, source string) error {
	if err := b.docker.CreateVolume(ctx, run.name); err != nil {
		return err
	}
	if err := b.egress(ctx, run); err != nil {
		return err
	}
	box := b.sandbox(run.name, run.name, run.marks, "build")
	box.Hosts = []string{"proxy:" + run.proxyAt}
	id, err := b.docker.Create(ctx, box)
	if err != nil {
		return err
	}
	run.builder = id
	if err := b.putSource(ctx, id, run.marks.secret, source); err != nil {
		return err
	}
	return b.trustBuildCA(ctx, run)
}

// runSandbox starts the build, watches its scratch and waits for it within the time limit ctx carries, then gives
// the build's verdict.
func (b *Builder) runSandbox(ctx context.Context, run *sandboxRun) error {
	if err := b.docker.Start(ctx, run.builder); err != nil {
		return err
	}
	watching, stopWatching := context.WithCancel(ctx)
	defer stopWatching()
	watched := make(chan struct{})
	go func() {
		defer close(watched)
		b.watchScratch(watching, run.name, &run.stopped, func() { _ = b.docker.Kill(watching, run.builder) })
	}()
	exit, err := b.docker.Wait(ctx, run.builder)
	stopWatching()
	<-watched
	if code := run.stopped.Load(); code != nil {
		return failed(*code)
	}
	if err != nil {
		return err
	}
	return b.verdict(ctx, run, exit)
}

// verdict reads why a build that stopped failed: the memory quota, a canary in its output, a host the proxy refused,
// the engine's disk below the floor, or a non-zero exit.
func (b *Builder) verdict(ctx context.Context, run *sandboxRun, exit int64) error {
	state, err := b.docker.Inspect(ctx, run.builder)
	if err != nil {
		return err
	}
	if state.OOMKilled || exit == 137 {
		return failed(CodeQuota)
	}
	logs, err := b.docker.Logs(ctx, run.builder)
	if err != nil {
		return err
	}
	if code, ok := run.marks.caught(logs); ok {
		return failed(code)
	}
	refused, err := b.docker.Logs(ctx, run.proxy)
	if err != nil {
		return err
	}
	if hosts := egressproxy.RefusedHosts(refused); len(hosts) > 0 {
		unanswered := egressproxy.RegistryUnanswered(refused)
		return &Failure{Code: CodeHostRefused, Host: hosts[0], Registry: b.cfg.Registry, Unanswered: unanswered}
	}
	if exit == exitDiskLow {
		return failed(CodeDiskLow)
	}
	if exit != 0 {
		return failed(CodeFailed)
	}
	return nil
}

// removeRun removes the build's containers and network; a run that has none yet removes nothing.
func (b *Builder) removeRun(ctx context.Context, run *sandboxRun) {
	_ = b.docker.Remove(ctx, run.name+"-probe")
	_ = b.docker.Remove(ctx, run.name)
	_ = b.docker.Remove(ctx, run.name+"-proxy")
	_ = b.docker.RemoveNetwork(ctx, run.name)
}

// registryLookup is how long the builder waits to resolve the registry for the proxy.
const registryLookup = 10 * time.Second

// registryHosts is the registry's name with each IPv4 address the connector resolves for it, or every address when it
// has none, as /etc/hosts lines of the proxy. The proxy joins the build's internal network, so the engine points its
// resolver at the engine's DNS server, which a sandbox under gVisor cannot reach: without these lines it cannot name
// the registry and refuses every fetch. A registry given as an address, or one that does not resolve, adds none.
func (b *Builder) registryHosts(ctx context.Context) []string {
	name, _, err := net.SplitHostPort(b.cfg.Registry)
	if err != nil || name == "" || net.ParseIP(name) != nil {
		return nil
	}
	ctx, stop := context.WithTimeout(ctx, registryLookup)
	defer stop()
	addresses, err := b.lookup(ctx, name)
	if err != nil {
		return nil
	}
	v4 := slices.DeleteFunc(slices.Clone(addresses), func(a string) bool {
		ip := net.ParseIP(a)
		return ip == nil || ip.To4() == nil
	})
	if len(v4) > 0 {
		addresses = v4
	}
	hosts := make([]string, 0, len(addresses))
	for _, address := range addresses {
		hosts = append(hosts, name+":"+address)
	}
	return hosts
}
