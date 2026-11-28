package engine

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/scope"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// slimFrom is the size of a loop's shared context from which an item call names it by digest instead of carrying it.
// A smaller one costs less to send whole than the extra call that hands it to the worker.
const slimFrom = 4 << 10

// dropWithin bounds the call that tells the worker a drive ended.
const dropWithin = 5 * time.Second

// ContextHolder is what a worker may also do: hold a run's context, sent once, for the item calls that name it by
// digest, and drop a run's contexts when its drive ends (FR-18). A worker that cannot gets the full context on every
// call, as before.
type ContextHolder interface {
	Hold(ctx context.Context, req wire.HoldRequest) (wire.HoldResponse, error)
	Drop(ctx context.Context, req wire.DropRequest) (wire.DropResponse, error)
}

// sentContext is the context one worker call carries: the full context, or what the item set with the held context
// it lays over.
type sentContext struct {
	values map[string]any
	held   *wire.HeldContext
}

// heldContexts is what the worker holds for this drive of the run, by digest. It goes off for the rest of the drive
// once the worker cannot hold a context, so every call carries the full context again.
type heldContexts struct {
	mu    sync.Mutex
	off   bool
	bases map[string]*scope.Base
}

// contextFor gives the full context a worker call carries for a step on the scope: every value set so far. It is the
// one seam every step's call takes its context through (W0).
func (r *runner) contextFor(s *scope.Scope) map[string]any {
	return s.Snapshot()
}

// itemContext gives the context a /map or /execute call carries for a step on the scope. Step code may read any
// earlier value: a call that names a held context gets the same full context in the worker, which lays the call's
// values over it. A scope no loop made, a small shared context or a worker that cannot hold one gets it whole.
func (r *runner) itemContext(ctx context.Context, s *scope.Scope) sentContext {
	base, own := s.Slim()
	if base == nil {
		return sentContext{values: own}
	}
	holder, can := r.e.options.Workers.At(r.run.Worker).(ContextHolder)
	if !can {
		return sentContext{values: base.Joined(own)}
	}
	digest, held := r.contexts.hold(ctx, r, holder, base)
	if !held {
		return sentContext{values: base.Joined(own)}
	}
	return sentContext{values: own, held: &wire.HeldContext{Run: r.run.ID, Digest: digest}}
}

// hold makes sure the worker holds a base big enough to be worth it, and gives its digest.
func (h *heldContexts) hold(ctx context.Context, r *runner, holder ContextHolder, base *scope.Base) (string, bool) {
	digest, size, err := base.Digest()
	if err != nil || size < slimFrom {
		return "", false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.off {
		return "", false
	}
	if _, sent := h.bases[digest]; sent {
		return digest, true
	}
	if !h.give(ctx, r, holder, base) {
		h.off = true
		return "", false
	}
	if h.bases == nil {
		h.bases = map[string]*scope.Base{}
	}
	h.bases[digest] = base
	return digest, true
}

// give sends a base to the worker. The caller holds the lock.
func (h *heldContexts) give(ctx context.Context, r *runner, holder ContextHolder, base *scope.Base) bool {
	text, digest, err := base.Text()
	if err == nil {
		_, err = holder.Hold(ctx, wire.HoldRequest{Run: r.run.ID, Digest: digest, Text: string(text)})
	}
	if err != nil {
		r.e.options.Logger.Warn("the worker did not take a loop's context, so each item call carries it whole",
			slog.String("runId", r.run.ID), slog.Any("error", err))
		return false
	}
	return true
}

// resend gives the worker a base again after it answered context-unknown, and gives the base to build the full
// context from when the worker still does not take it. It gives nil for a digest this drive never sent.
func (h *heldContexts) resend(ctx context.Context, r *runner, named *wire.HeldContext) (*scope.Base, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	base := h.bases[named.Digest]
	if base == nil {
		return nil, false
	}
	holder, can := r.e.options.Workers.At(r.run.Worker).(ContextHolder)
	return base, can && h.give(ctx, r, holder, base)
}

// drop tells the worker this drive ended, so it drops every context it holds for the run (INV-11).
func (r *runner) dropContexts(ctx context.Context) {
	r.contexts.mu.Lock()
	sent := len(r.contexts.bases) > 0
	r.contexts.bases = nil
	r.contexts.mu.Unlock()
	holder, can := r.e.options.Workers.At(r.run.Worker).(ContextHolder)
	if !sent || !can {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), dropWithin)
	defer cancel()
	if _, err := holder.Drop(ctx, wire.DropRequest{Run: r.run.ID}); err != nil {
		r.e.options.Logger.Warn("the worker was not told a drive ended; it drops the run's contexts as it fills up",
			slog.String("runId", r.run.ID), slog.Any("error", err))
	}
}

// send makes one worker call that may name a held context. When the worker answers context-unknown, it gives the
// worker the context again and sends the call once more, and then with the full context when the worker still does
// not hold it (AC-39).
func (r *runner) send(ctx context.Context, sent sentContext, call func(sentContext) error) error {
	err := call(sent)
	if sent.held == nil || !errors.Is(err, wire.ErrContextUnknown) {
		return err
	}
	base, given := r.contexts.resend(ctx, r, sent.held)
	if base == nil {
		return err
	}
	if given {
		if err = call(sent); !errors.Is(err, wire.ErrContextUnknown) {
			return err
		}
	}
	return call(sentContext{values: base.Joined(sent.values)})
}
