package builder

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/engine"
)

// The paths inside the builder container.
const (
	buildDir   = "/build"
	outputPath = "/build/src/.baori"
	cleanupFor = 2 * time.Minute
)

// sandboxRun is one build's names, canaries, container ids and the proxy's address on the build's network.
type sandboxRun struct {
	name    string
	proxy   string
	proxyAt string
	builder string
	marks   canaries
	full    atomic.Bool
}

// sandboxed runs one build in its own sandbox: a scratch volume, an internal network with the egress proxy, and the
// builder container. It always removes the containers and the network; a failed build also removes its scratch. A
// build that succeeds is recorded on the state volume, so retention removes it after a restart too.
func (b *Builder) sandboxed(ctx context.Context, release, source string) (chain.BuildResult, error) {
	marks, err := newCanaries()
	if err != nil {
		return chain.BuildResult{}, err
	}
	run := &sandboxRun{name: "baori-build-" + strings.TrimPrefix(source, "sha256:")[:16], marks: marks}
	cleanup, stop := context.WithTimeout(context.WithoutCancel(ctx), cleanupFor)
	defer stop()
	defer b.removeRun(cleanup, run)
	result, err := b.buildIn(ctx, run, source)
	if err != nil {
		_ = b.docker.RemoveVolume(cleanup, run.name)
		return chain.BuildResult{}, err
	}
	result.ReleaseDigest = release
	record := kept{Image: result.Image, Volume: run.name}
	if err := b.keep(release, record); err != nil {
		_ = b.docker.RemoveImage(cleanup, result.Image)
		_ = b.docker.RemoveVolume(cleanup, run.name)
		return chain.BuildResult{}, err
	}
	b.mu.Lock()
	b.built[result.Image] = built{volume: run.name, release: release}
	b.images[release] = record
	b.mu.Unlock()
	return result, nil
}

func (b *Builder) buildIn(ctx context.Context, run *sandboxRun, source string) (chain.BuildResult, error) {
	b.removeRun(ctx, run)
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
	built := engine.ImageBuild{Tag: run.name + ":built", Context: imageContext(b.cfg, files)}
	image, err := b.docker.BuildImage(ctx, built)
	if err != nil {
		return chain.BuildResult{}, failed(CodeFailed)
	}
	return chain.BuildResult{Image: image}, nil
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
	return b.putSource(ctx, run, source)
}

// runSandbox starts the build, watches its scratch, waits within the time limit and gives the build's verdict.
func (b *Builder) runSandbox(ctx context.Context, run *sandboxRun) error {
	limited, cancel := context.WithTimeout(ctx, b.cfg.Timeout)
	defer cancel()
	if err := b.docker.Start(limited, run.builder); err != nil {
		return err
	}
	watching, stopWatching := context.WithCancel(limited)
	defer stopWatching()
	watched := make(chan struct{})
	go func() {
		defer close(watched)
		b.watchScratch(watching, run.name, &run.full, func() { _ = b.docker.Kill(watching, run.builder) })
	}()
	exit, err := b.docker.Wait(limited, run.builder)
	stopWatching()
	<-watched
	if errors.Is(limited.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
		_ = b.docker.Kill(context.WithoutCancel(ctx), run.builder)
		return failed(CodeTimeout)
	}
	if run.full.Load() {
		return failed(CodeScratchFull)
	}
	if err != nil {
		return err
	}
	return b.verdict(ctx, run, exit)
}

// verdict reads why a build that stopped failed: the memory quota, a canary in its output, a host the proxy refused,
// or a non-zero exit.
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
	if hosts := RefusedHosts(refused); len(hosts) > 0 {
		return &Failure{Code: CodeHostRefused, Host: hosts[0], Registry: b.cfg.Registry}
	}
	if exit != 0 {
		return failed(CodeFailed)
	}
	return nil
}

// removeRun removes the build's containers and network; a run that has none yet removes nothing.
func (b *Builder) removeRun(ctx context.Context, run *sandboxRun) {
	_ = b.docker.Remove(ctx, run.name)
	_ = b.docker.Remove(ctx, run.name+"-proxy")
	_ = b.docker.RemoveNetwork(ctx, run.name)
}
