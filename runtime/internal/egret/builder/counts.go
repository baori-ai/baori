package builder

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/engine"
)

// Observe gives the last build and the builder's counters for observed state, in the shape of Observer.Build: nil
// for the last build before any build was asked for.
func (b *Builder) Observe(context.Context) (*egret.BuildState, *egret.BuilderCounts) {
	b.mu.Lock()
	defer b.mu.Unlock()
	counts := b.counts
	counts.QueueWaitSeconds = int(b.waited / time.Second)
	if b.last == nil {
		return nil, &counts
	}
	last := *b.last
	return &last, &counts
}

// Live gives the last verified-when-live result for observed state, in the shape of Observer.Live, and nil before
// the first.
func (b *Builder) Live(context.Context) *egret.LiveResult {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.live == nil {
		return nil
	}
	live := *b.live
	return &live
}

func (b *Builder) state(state egret.BuildState) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.last = &state
}

func (b *Builder) addWait(waited time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.waited += waited
}

// note records a build refused before it was queued: a missing sandbox runtime is counted.
func (b *Builder) note(release string, err error) {
	code := codeOf(err)
	b.mu.Lock()
	defer b.mu.Unlock()
	if code == CodeSandboxMissing {
		b.counts.RefusedSandboxMissing++
	}
	b.last = &egret.BuildState{State: egret.BuildFailed, ReleaseDigest: release, Code: code}
}

// ran records a build that ran: counted, and failed with its code when it failed.
func (b *Builder) ran(release string, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.counts.BuildsRun++
	if err == nil {
		b.last = &egret.BuildState{State: egret.BuildBuilt, ReleaseDigest: release}
		return
	}
	b.counts.BuildsFailed++
	b.last = &egret.BuildState{State: egret.BuildFailed, ReleaseDigest: release, Code: codeOf(err)}
}

// codeOf is the builder code of a failure, and builder-failed for any other error.
func codeOf(err error) string {
	var failure *Failure
	if errors.As(err, &failure) {
		return failure.Code
	}
	return CodeFailed
}

// KeepLatestTestCopy records the release whose build made image as the one build a test copy keeps, and removes the
// build of the release it kept before, so a test copy keeps only its latest build. The earlier build is removed by
// its release's name alone, never with force: an image another release shares keeps its other names, and an image a
// container still runs stays until the retention sweep removes it later.
func (b *Builder) KeepLatestTestCopy(ctx context.Context, testCopy, image string) error {
	b.mu.Lock()
	previous, current := b.copyOf[testCopy], b.latest[image]
	if current != "" {
		b.copyOf[testCopy] = current
	}
	b.mu.Unlock()
	if previous == "" || current == "" || previous == current {
		return nil
	}
	err := b.RemoveBuild(ctx, previous)
	var said *engine.APIError
	if errors.As(err, &said) && said.Status == http.StatusConflict {
		return nil
	}
	return err
}
