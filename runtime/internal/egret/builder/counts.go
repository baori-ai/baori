package builder

import (
	"context"
	"errors"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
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

// KeepLatestTestCopy records image as the one build a test copy keeps and removes the image it kept before, so a test
// copy keeps only its latest build. A production or staging image is never passed here; the release retention sweep
// removes those.
func (b *Builder) KeepLatestTestCopy(ctx context.Context, testCopy, image string) error {
	b.mu.Lock()
	previous := b.copies[testCopy]
	b.copies[testCopy] = image
	b.mu.Unlock()
	if previous == "" || previous == image {
		return nil
	}
	return b.docker.RemoveImage(ctx, previous)
}
