package main

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/apply"
	"github.com/baori-ai/baori/runtime/internal/egret/road"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// goLiveRunner is the desired runner the road hands uploads to: the apply pipeline's runner, keeping each production
// upload that waits for its Go live confirmation so the confirmation runs it, with no second upload.
type goLiveRunner struct {
	inner    seams.DesiredRunner
	waiting  *waitingUploads
	progress *road.Progress
}

// runner is the pipeline's desired runner with the waiting production uploads kept.
func (r *roadParts) runner(pipe *apply.Pipeline) *goLiveRunner {
	return &goLiveRunner{inner: pipe.Desired(), waiting: r.waiting, progress: r.progress}
}

// Run runs an upload and keeps it while it waits for its Go live confirmation.
func (g *goLiveRunner) Run(ctx context.Context, up seams.DesiredUpload) seams.Outcome {
	outcome := g.inner.Run(ctx, up)
	if outcome.Pending {
		g.waiting.hold(up)
	}
	return outcome
}

// confirmed runs the upload a person confirmed on the Go live page; the gate now finds the confirmation.
func (g *goLiveRunner) confirmed(ctx context.Context, c seams.Confirmation) {
	up, ok := g.waiting.take(c.ReleaseDigest)
	if !ok {
		return
	}
	outcome := g.inner.Run(ctx, up)
	g.progress.Set(up.Environment, c.ReleaseDigest, outcome.Stage)
	if outcome.Pending {
		g.waiting.hold(up)
	}
}

// coSigned is when the Touch ID approval statement of a waiting release was issued, for the Go live page.
func (g *goLiveRunner) coSigned(_ context.Context, releaseDigest string) (time.Time, bool) {
	up, ok := g.waiting.get(releaseDigest)
	if !ok || len(up.ApprovalBundle) == 0 {
		return time.Time{}, false
	}
	envelope, err := dsse.EnvelopeOfBundle(up.ApprovalBundle)
	if err != nil {
		return time.Time{}, false
	}
	payload, ok := dsse.StrictBase64(envelope.Payload)
	var statement contract.ApprovalStatement
	if !ok || json.Unmarshal(payload, &statement) != nil {
		return time.Time{}, false
	}
	issued, err := time.Parse(time.RFC3339, string(statement.IssuedAt))
	return issued, err == nil
}

// waitingUploads are the production uploads waiting for their Go live confirmation, by release digest, in memory: a
// restart forgets them and the laptop sends the release again.
type waitingUploads struct {
	mu   sync.Mutex
	held map[string]seams.DesiredUpload
}

// maxWaiting bounds the uploads kept waiting; the oldest goes first.
const maxWaiting = 8

func (u *waitingUploads) hold(up seams.DesiredUpload) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if len(u.held) >= maxWaiting {
		for digest := range u.held {
			delete(u.held, digest)
			break
		}
	}
	u.held[up.Desired.ReleaseDigest] = up
}

func (u *waitingUploads) get(digest string) (seams.DesiredUpload, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	up, ok := u.held[digest]
	return up, ok
}

func (u *waitingUploads) take(digest string) (seams.DesiredUpload, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	up, ok := u.held[digest]
	delete(u.held, digest)
	return up, ok
}
