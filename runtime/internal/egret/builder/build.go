package builder

import (
	"context"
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

// Builder is the server builder. It is safe for concurrent use; every build runs in its own sandbox.
type Builder struct {
	cfg      Config
	docker   *engine.Client
	sources  chain.SourceStore
	free     func(dir string) (uint64, error)
	runtimes []string
	gate     *gate
	mu       sync.Mutex
	counts   egret.BuilderCounts
	waited   time.Duration
	last     *egret.BuildState
	live     *egret.LiveResult
	built    map[string]built
	copies   map[string]string
	images   map[string]kept
}

// built is what a successful build leaves until its image is verified: the scratch volume and the release.
type built struct {
	volume  string
	release string
}

// New returns a builder over the host Docker socket that knows no earlier build; Open also reads the builds an
// earlier run recorded on the state volume.
func New(options Options) *Builder {
	return &Builder{
		cfg: options.Config, docker: options.Docker, sources: options.Sources, free: FreeBytes,
		runtimes: []string{RuntimeGVisor, RuntimeKata}, gate: newGate(options.Config.Slots, options.Config.Queue),
		built: map[string]built{}, copies: map[string]string{}, images: map[string]kept{},
	}
}

// Build builds the source archive a signed release names into the B26 agent image. It refuses before anything
// starts when the sandbox runtime is missing (builder-sandbox-missing) or the state volume is low on space
// (builder-disk-low); joins a build of the same source already running or waiting; waits for one of the slots; and
// refuses with builder-busy when the queue is full. A failure is a Failure with its builder code.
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
	if !owner {
		return run.wait(ctx)
	}
	defer b.gate.finish(source, run)
	b.state(egret.BuildState{State: egret.BuildQueued, ReleaseDigest: release.Digest})
	waited, err := b.gate.take(ctx)
	b.gate.leave()
	b.addWait(waited)
	if err != nil {
		run.err = err
		return chain.BuildResult{}, err
	}
	defer b.gate.release()
	b.state(egret.BuildState{State: egret.BuildBuilding, ReleaseDigest: release.Digest})
	run.result, run.err = b.sandboxed(ctx, release.Digest, source)
	b.ran(release.Digest, run.err)
	return run.result, run.err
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
