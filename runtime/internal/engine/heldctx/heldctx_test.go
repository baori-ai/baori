package heldctx_test

import (
	"context"
	"errors"
	"log/slog"
	"reflect"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/heldctx"
	"github.com/baori-ai/baori/runtime/internal/engine/scope"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// holder is a worker that holds contexts, refusing a hold or a drop when told to, and counts what it was sent.
type holder struct {
	refuseHold, refuseDrop bool
	holds, drops           int
}

func (h *holder) Hold(context.Context, wire.HoldRequest) (wire.HoldResponse, error) {
	h.holds++
	if h.refuseHold {
		return wire.HoldResponse{}, errors.New("the worker is full")
	}
	return wire.HoldResponse{Held: true}, nil
}

func (h *holder) Drop(context.Context, wire.DropRequest) (wire.DropResponse, error) {
	h.drops++
	if h.refuseDrop {
		return wire.DropResponse{}, errors.New("the worker went away")
	}
	return wire.DropResponse{}, nil
}

// run gives a run's top scope, the scope no loop made.
func run() *scope.Scope { return scope.New(map[string]any{"orderId": "A"}, nil) }

// item gives an item scope of a loop whose shared context holds lines of the given size.
func item(size int) *scope.Scope {
	top := run()
	top.Set("gather", map[string]any{"lines": strings.Repeat("x", size)}, false)
	child := top.Child()
	child.Set("item", map[string]any{"sku": "a"}, true)
	return child
}

func drive(h heldctx.Holder) heldctx.Drive {
	return heldctx.Drive{Run: "run-held", Holder: h, Logger: slog.New(slog.DiscardHandler)}
}

// full lays what a call carries over the base it names, as the worker does.
func full(s *scope.Scope, sent heldctx.Sent) map[string]any {
	if sent.Held == nil {
		return sent.Values
	}
	base, _ := s.Slim()
	return base.Joined(sent.Values)
}

// @obligation AC-39
func TestAC39ItemCarriesTheFullContextOrNamesTheHeldOne(t *testing.T) {
	top := run()
	cases := map[string]struct {
		scope   *scope.Scope
		holder  heldctx.Holder
		named   bool
		refused bool
	}{
		"a scope no loop made":         {scope: top, holder: &holder{}},
		"a worker that cannot hold":    {scope: item(heldctx.SlimFrom)},
		"a small shared context":       {scope: item(10), holder: &holder{}},
		"a big shared context":         {scope: item(heldctx.SlimFrom), holder: &holder{}, named: true},
		"a worker that refuses a hold": {scope: item(heldctx.SlimFrom), holder: &holder{refuseHold: true}, refused: true},
	}
	for name, c := range cases {
		var contexts heldctx.Contexts
		sent := contexts.Item(context.Background(), drive(c.holder), c.scope)
		if (sent.Held != nil) != c.named || !reflect.DeepEqual(full(c.scope, sent), c.scope.Snapshot()) {
			t.Errorf("%s: sent %+v, named %v, want the full context named %v", name, sent, sent.Held != nil, c.named)
		}
		again := contexts.Item(context.Background(), drive(c.holder), c.scope)
		if (again.Held != nil) != c.named {
			t.Errorf("%s: the second call named %v, want %v", name, again.Held != nil, c.named)
		}
		if h, ok := c.holder.(*holder); ok && c.refused && h.holds != 1 {
			t.Errorf("%s: the worker was asked to hold %d times, want once before the drive goes off", name, h.holds)
		}
	}
}

func TestItemSendsAnUnencodableContextWhole(t *testing.T) {
	top := run()
	top.Set("gather", map[string]any{"lines": strings.Repeat("x", heldctx.SlimFrom), "bad": make(chan int)}, false)
	child := top.Child()
	var contexts heldctx.Contexts
	if sent := contexts.Item(context.Background(), drive(&holder{}), child); sent.Held != nil {
		t.Fatalf("a context with no JSON text was named: %+v", sent)
	}
}

// @obligation AC-39
func TestAC39SendResendsTheContextThenSendsItWhole(t *testing.T) {
	cases := map[string]struct {
		unknown  int
		refuse   bool
		forget   bool
		calls    int
		lastFull bool
		err      error
	}{
		"a worker that holds it":           {unknown: 0, calls: 1},
		"a worker that lost it once":       {unknown: 1, calls: 2},
		"a worker that never takes it":     {unknown: 2, calls: 3, lastFull: true},
		"a worker that refuses it again":   {unknown: 1, refuse: true, calls: 2, lastFull: true},
		"a drive that dropped its context": {unknown: 1, forget: true, calls: 1, err: wire.ErrContextUnknown},
	}
	for name, c := range cases {
		s := item(heldctx.SlimFrom)
		h := &holder{}
		d := drive(h)
		var contexts heldctx.Contexts
		calls, last := 0, heldctx.Sent{}
		err := contexts.Send(context.Background(), d, s, func(sent heldctx.Sent) error {
			calls, last = calls+1, sent
			if c.forget {
				contexts.Drop(context.Background(), d)
			}
			h.refuseHold = c.refuse
			if calls <= c.unknown {
				return wire.ErrContextUnknown
			}
			return nil
		})
		if !errors.Is(err, c.err) || calls != c.calls || (last.Held == nil) != c.lastFull {
			t.Errorf("%s: %v after %d calls, last named %v; want %v after %d, whole %v",
				name, err, calls, last.Held != nil, c.err, c.calls, c.lastFull)
		}
		if c.lastFull && !reflect.DeepEqual(last.Values, s.Snapshot()) {
			t.Errorf("%s: the last call carried %v, want the full context", name, last.Values)
		}
	}
}

func TestSendGivesTheBaseBackWhenTheWorkerCannotHoldAgain(t *testing.T) {
	s := item(heldctx.SlimFrom)
	var contexts heldctx.Contexts
	calls := 0
	err := contexts.Send(context.Background(), drive(&holder{}), s, func(heldctx.Sent) error {
		calls++
		return wire.ErrContextUnknown
	})
	if !errors.Is(err, wire.ErrContextUnknown) || calls != 3 {
		t.Fatalf("got %v after %d calls, want the worker's answer after three", err, calls)
	}
	err = contexts.Send(context.Background(), drive(nil), s, func(heldctx.Sent) error { return nil })
	if err != nil {
		t.Fatalf("a worker that cannot hold gave %v", err)
	}
}

// @obligation INV-11
func TestINV11DropTellsTheWorkerOnlyWhenItHoldsSomething(t *testing.T) {
	workers := map[string]*holder{"a worker that drops": {}, "a worker that fails the drop": {refuseDrop: true}}
	for name, h := range workers {
		var contexts heldctx.Contexts
		contexts.Drop(context.Background(), drive(h))
		if h.drops != 0 {
			t.Errorf("%s: a drive that sent nothing told the worker %d times", name, h.drops)
		}
		contexts.Item(context.Background(), drive(h), item(heldctx.SlimFrom))
		contexts.Drop(context.Background(), drive(h))
		contexts.Drop(context.Background(), drive(nil))
		if h.drops != 1 {
			t.Errorf("%s: the worker was told %d times, want once", name, h.drops)
		}
	}
}
