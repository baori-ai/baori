package builder

import (
	"context"
	"net"
	"regexp"
	"slices"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/engine"
)

// digestShape is a source or release digest as the contract writes it.
var digestShape = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// Options is what a builder is made from: its configuration, the Docker Engine API client on the host socket and
// the source store the archives are read from.
type Options struct {
	Config  Config
	Docker  *engine.Client
	Sources chain.SourceStore
}

// Builder is the server builder. It is safe for concurrent use; every build runs in its own sandbox. images holds the
// build of each release by its digest, latest the release an image was last adopted for, and copyOf the release each
// test copy keeps. measuring keeps the builder's own scratch measurements from overlapping, which the engine refuses.
type Builder struct {
	cfg       Config
	docker    *engine.Client
	sources   chain.SourceStore
	free      func(dir string) (uint64, error)
	lookup    func(ctx context.Context, host string) ([]string, error)
	runtimes  []string
	gate      *gate
	mu        sync.Mutex
	measuring sync.Mutex
	counts    egret.BuilderCounts
	waited    time.Duration
	last      *egret.BuildState
	live      *egret.LiveResult
	images    map[string]kept
	latest    map[string]string
	copyOf    map[string]string
}

// New returns a builder over the host Docker socket that knows no earlier build; Open also reads the builds an
// earlier run recorded on the state volume.
func New(options Options) *Builder {
	return &Builder{
		cfg: options.Config, docker: options.Docker, sources: options.Sources, free: FreeBytes,
		lookup:   net.DefaultResolver.LookupHost,
		runtimes: []string{RuntimeGVisor, RuntimeKata}, gate: newGate(options.Config.Slots, options.Config.Queue),
		images: map[string]kept{}, latest: map[string]string{}, copyOf: map[string]string{},
	}
}

// Build builds the source archive a signed release names into the B26 agent image. It refuses before anything
// starts when the sandbox runtime is missing (builder-sandbox-missing) or the state volume is low on space
// (builder-disk-low); joins a build of the same source already running or waiting; waits for one of the slots; and
// refuses with builder-busy when the queue is full. The build runs to its end even when the caller that started it
// stops waiting, so a caller that joined it still gets its result. Every caller's release is recorded with the
// image, so each release's build is removed on its own. A failure is a Failure with its builder code.
func (b *Builder) Build(ctx context.Context, release chain.Signed, source string) (chain.BuildResult, error) {
	if !digestShape.MatchString(source) || !digestShape.MatchString(release.Digest) {
		return chain.BuildResult{}, failed(CodeFailed)
	}
	if err := b.admit(ctx); err != nil {
		b.note(release.Digest, err)
		return chain.BuildResult{}, err
	}
	run, owner, err := b.gate.join(source)
	if err != nil {
		return chain.BuildResult{}, err
	}
	if owner {
		go b.own(context.WithoutCancel(ctx), run, release.Digest, source)
	}
	result, err := run.wait(ctx)
	if err != nil {
		return chain.BuildResult{}, err
	}
	if err := b.adopt(ctx, release.Digest, source, result.Image); err != nil {
		return chain.BuildResult{}, err
	}
	return chain.BuildResult{Image: result.Image, ReleaseDigest: release.Digest}, nil
}

// own runs a build for everyone who asks for its source: it waits in the queue for a slot, builds within the time
// limit and hands the result to every caller.
func (b *Builder) own(ctx context.Context, run *job, release, source string) {
	defer b.gate.finish(source, run)
	b.state(egret.BuildState{State: egret.BuildQueued, ReleaseDigest: release})
	waited, err := b.gate.take(ctx)
	b.gate.leave()
	b.addWait(waited)
	if err != nil {
		run.err = err
		return
	}
	defer b.gate.release()
	b.state(egret.BuildState{State: egret.BuildBuilding, ReleaseDigest: release})
	run.result, run.err = b.sandboxed(ctx, release, source)
	b.ran(release, run.err)
}

// admit checks the sandbox runtime, then the free space.
func (b *Builder) admit(ctx context.Context) error {
	if err := b.sandboxReady(ctx); err != nil {
		return err
	}
	return b.enoughDisk()
}

// sandboxReady refuses with builder-sandbox-missing unless the engine has the configured VM-class runtime. An engine
// that does not answer refuses the same way: the builder fails closed.
func (b *Builder) sandboxReady(ctx context.Context) error {
	info, err := b.docker.Info(ctx)
	if err != nil {
		return failed(CodeSandboxMissing)
	}
	if _, ok := info.Runtimes[b.cfg.Runtime]; !ok || !slices.Contains(b.runtimes, b.cfg.Runtime) {
		return failed(CodeSandboxMissing)
	}
	return nil
}
