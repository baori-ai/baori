package engine_test

import (
	"context"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/runlock"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// stealsTheLease scripts a step whose call sees another guard process take the run's lease, then returns once the
// drive's context ends, as a worker answering after a long pause would.
func stealsTheLease(b *bench, calls *atomic.Int32) {
	b.stub.On("first", script(func(ctx context.Context, _ wire.ExecuteRequest) (wire.ExecuteResponse, error) {
		calls.Add(1)
		running, err := b.store.Runs(store.RunRunning)
		if err != nil || len(running) != 1 {
			b.t.Errorf("the running run was not found: %v", err)
			return wire.ExecuteResponse{}, err
		}
		now := time.Now()
		thief := store.Lease{Scope: store.LeaseRun, Key: running[0].ID, Holder: "b", Until: now.Add(10 * runlock.Term)}
		if _, taken, _ := b.store.TakeLease(thief, now.Add(2*runlock.Term)); !taken {
			b.t.Error("the other guard did not take the lease")
		}
		<-ctx.Done()
		return wire.ExecuteResponse{Output: map[string]any{}}, nil
	}))
	b.stub.On("second", script(func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
		calls.Add(1)
		return wire.ExecuteResponse{Output: map[string]any{}}, nil
	}))
}

func TestAC119ALostLeaseStopsTheDriveBeforeItDispatchesAnotherStep(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		e := engine.New(engine.Options{
			Store: b.store, Worker: b.stub, Hub: b.hub, IDs: b.ids, Logger: slog.New(slog.DiscardHandler),
			Leases: &runlock.Leases{Store: b.store, Holder: "a", Clock: scheduler.SystemClock{}},
		})
		defer e.Close()
		var calls atomic.Int32
		stealsTheLease(b, &calls)
		p := planOf(t, `{"id":"first","kind":"tool","tool":"first","access":"read"}`,
			`{"id":"second","kind":"tool","tool":"second","access":"write"}`)
		runID, err := e.Start(engine.StartRequest{Plan: p})
		if err != nil {
			t.Fatal(err)
		}
		e.Wait()
		if got := calls.Load(); got != 1 {
			t.Errorf("the worker was called %d times after the lease was lost", got)
		}
		expect(t, "status of a run whose lease was lost", b.status(runID), store.RunRunning)
		if open, _ := b.store.Unresolved(runID); len(open) != 0 {
			t.Errorf("an operation was recorded after the lease was lost: %+v", open)
		}
	})
}
