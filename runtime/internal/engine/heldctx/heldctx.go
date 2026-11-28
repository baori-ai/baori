// Package heldctx sends a loop's shared context to the worker once per drive, so each item call names it by digest
// instead of carrying it whole (FR-18). A worker that cannot hold a context gets the full context on every call.
package heldctx

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/scope"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// SlimFrom is the size of a loop's shared context from which an item call names it by digest instead of carrying it.
// A smaller one costs less to send whole than the extra call that hands it to the worker.
const SlimFrom = 4 << 10

// dropWithin bounds the call that tells the worker a drive ended.
const dropWithin = 5 * time.Second

// Holder is what a worker may also do: hold a run's context, sent once, for the item calls that name it by digest,
// and drop a run's contexts when its drive ends (FR-18). A worker that cannot gets the full context on every call,
// as before.
type Holder interface {
	Hold(ctx context.Context, req wire.HoldRequest) (wire.HoldResponse, error)
	Drop(ctx context.Context, req wire.DropRequest) (wire.DropResponse, error)
}

// Drive is what one call reads of the run's drive: the run, the worker as a Holder (nil when it cannot hold a
// context) and the logger.
type Drive struct {
	Run    string
	Holder Holder
	Logger *slog.Logger
}

// Sent is the context one worker call carries: the full context, or what the item set with the held context it
// lays over.
type Sent struct {
	Values map[string]any
	Held   *wire.HeldContext
}

// Contexts is what the worker holds for this drive of the run, by digest. It goes off for the rest of the drive
// once the worker cannot hold a context, so every call carries the full context again.
type Contexts struct {
	mu    sync.Mutex
	off   bool
	bases map[string]*scope.Base
}

// Item gives the context a /map or /execute call carries for a step on the scope. Step code may read any earlier
// value: a call that names a held context gets the same full context in the worker, which lays the call's values
// over it. A scope no loop made, a small shared context or a worker that cannot hold one gets it whole.
func (h *Contexts) Item(ctx context.Context, d Drive, s *scope.Scope) Sent {
	base, own := s.Slim()
	if base == nil {
		return Sent{Values: own}
	}
	if d.Holder == nil {
		return Sent{Values: base.Joined(own)}
	}
	digest, held := h.hold(ctx, d, base)
	if !held {
		return Sent{Values: base.Joined(own)}
	}
	return Sent{Values: own, Held: &wire.HeldContext{Run: d.Run, Digest: digest}}
}

// hold makes sure the worker holds a base big enough to be worth it, and gives its digest.
func (h *Contexts) hold(ctx context.Context, d Drive, base *scope.Base) (string, bool) {
	digest, size, err := base.Digest()
	if err != nil || size < SlimFrom {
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
	if !give(ctx, d, base) {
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
func give(ctx context.Context, d Drive, base *scope.Base) bool {
	text, digest, err := base.Text()
	if err == nil {
		_, err = d.Holder.Hold(ctx, wire.HoldRequest{Run: d.Run, Digest: digest, Text: string(text)})
	}
	if err != nil {
		d.Logger.Warn("the worker did not take a loop's context, so each item call carries it whole",
			slog.String("runId", d.Run), slog.Any("error", err))
		return false
	}
	return true
}

// resend gives the worker a base again after it answered context-unknown, and gives the base to build the full
// context from when the worker still does not take it. It gives nil for a digest this drive never sent.
func (h *Contexts) resend(ctx context.Context, d Drive, named *wire.HeldContext) (*scope.Base, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	base := h.bases[named.Digest]
	if base == nil {
		return nil, false
	}
	return base, d.Holder != nil && give(ctx, d, base)
}

// Drop tells the worker this drive ended, so it drops every context it holds for the run (INV-11).
func (h *Contexts) Drop(ctx context.Context, d Drive) {
	h.mu.Lock()
	sent := len(h.bases) > 0
	h.bases = nil
	h.mu.Unlock()
	if !sent || d.Holder == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), dropWithin)
	defer cancel()
	if _, err := d.Holder.Drop(ctx, wire.DropRequest{Run: d.Run}); err != nil {
		d.Logger.Warn("the worker was not told a drive ended; it drops the run's contexts as it fills up",
			slog.String("runId", d.Run), slog.Any("error", err))
	}
}

// Send makes one worker call for a step on the scope, naming a held context when it can. When the worker answers
// context-unknown, it gives the worker the context again and sends the call once more, and then with the full
// context when the worker still does not hold it (AC-39).
func (h *Contexts) Send(ctx context.Context, d Drive, s *scope.Scope, call func(Sent) error) error {
	sent := h.Item(ctx, d, s)
	err := call(sent)
	if sent.Held == nil || !errors.Is(err, wire.ErrContextUnknown) {
		return err
	}
	base, given := h.resend(ctx, d, sent.Held)
	if base == nil {
		return err
	}
	if given {
		if err = call(sent); !errors.Is(err, wire.ErrContextUnknown) {
			return err
		}
	}
	return call(Sent{Values: base.Joined(sent.Values)})
}
