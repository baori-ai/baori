package engine_test

import (
	"context"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/slowtool"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

func waitOf(length string) string {
	return `{"id":"coolOff","kind":"wait","for":"` + length + `"}`
}

func TestFR64WaitsOf29And30SecondsStayInTheInvocationAnd31Parks(t *testing.T) {
	for length, parks := range map[string]bool{"29s": false, "30s": false, "31s": true} {
		inBubble(t, func(b *bench) {
			t := b.t
			e := b.newEngine(engine.ModeLive)
			defer e.Close()
			runID, err := e.Start(engine.StartRequest{Plan: planOf(t, waitOf(length), afterStep)})
			if err != nil {
				t.Fatal(err)
			}
			e.Wait()
			want := store.RunCompleted
			if parks {
				want = store.RunWaiting
			}
			expect(t, "status after a wait of "+length, b.status(runID), want)
		})
	}
}

func TestFR64AParkedWaitResumesFromAWakeWithNoProcessRunningInBetween(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		first := b.newEngine(engine.ModeLive)
		runID, err := first.Start(engine.StartRequest{Plan: planOf(t, waitOf("10m"), afterStep)})
		if err != nil {
			t.Fatal(err)
		}
		first.Wait()
		expect(t, "status once parked", b.status(runID), store.RunWaiting)
		expect(t, "a deadline wake is kept on the run", b.run(runID).Deadline.IsZero(), false)
		first.Close()
		pass(10*time.Minute + slowtool.Grace + time.Second)
		fresh := b.newEngine(engine.ModeLive)
		defer fresh.Close()
		expireNow(t, fresh)
		fresh.Wait()
		expect(t, "status after the wake", b.status(runID), store.RunCompleted)
		expect(t, "the wait shows its length", b.stepResult(runID, "coolOff").Output.(map[string]any)["waited"], "10m")
	})
}

const longRead = `{"id":"long","kind":"tool","tool":"slow","access":"read"}`

// invocation is an engine whose invocation ends at the given time, arming its wakes in a recorder; its first step
// takes 40 seconds.
func (b *bench) invocation(end time.Time, armed *wakestest.Recorder, calls *atomic.Int32) *engine.Engine {
	slow := script(func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
		calls.Add(1)
		pass(40 * time.Second)
		return wire.ExecuteResponse{Output: map[string]any{}}, nil
	})
	b.stub.On("long", slow)
	b.stub.On("slowAgain", slow)
	return engine.New(engine.Options{
		Store: b.store, Worker: b.stub, Hub: b.hub, IDs: b.ids, Logger: slog.New(slog.DiscardHandler),
		Mode: engine.ModeLive, Wakes: armed, InvocationEnd: end,
	})
}

func continues(armed *wakestest.Recorder) int {
	found := 0
	for _, call := range armed.Of("once") {
		if strings.HasPrefix(call.Wake.Name, "continue-") {
			found++
		}
	}
	return found
}

// AC-67 AC-63: a run whose invocation runs low saves, lets its lease go and continues in the next invocation from
// its record; a step that starts with a minute or more left stays in the invocation.
func TestAC67AC63ARunWhoseInvocationRunsLowContinuesInTheNextFromItsRecord(t *testing.T) {
	t.Run("AC-67, AC-63: a run whose invocation runs low continues in the next from its record", func(t *testing.T) {
		inBubble(t, func(b *bench) {
			t := b.t
			armed, calls := &wakestest.Recorder{}, &atomic.Int32{}
			first := b.invocation(time.Now().Add(90*time.Second), armed, calls)
			runID, err := first.Start(engine.StartRequest{Plan: planOf(t, longRead, afterStep)})
			if err != nil {
				t.Fatal(err)
			}
			first.Wait()
			first.Close()
			expect(t, "status as the invocation ends", b.status(runID), store.RunRunning)
			_, saved, _ := b.store.LoadRun(runID)
			expect(t, "steps saved before the split", len(saved), 1)
			expect(t, "continue wakes armed", continues(armed), 1)
			next := b.invocation(time.Now().Add(15*time.Minute), armed, calls)
			defer next.Close()
			if err := next.ResumeLapsed(); err != nil {
				t.Fatal(err)
			}
			next.Wait()
			expect(t, "status in the next invocation", b.status(runID), store.RunCompleted)
			expect(t, "the first step ran once", calls.Load(), int32(1))
			expect(t, "continue wakes after a step with time left", continues(armed), 1)
		})
	})
}

// AC-63: on a server, with no invocation end, no step boundary adds an invocation.
func TestAC63NoStepBoundaryAddsAnInvocationOnAServer(t *testing.T) {
	t.Run("AC-63: no step boundary adds an invocation on a server", func(t *testing.T) {
		inBubble(t, func(b *bench) {
			t := b.t
			armed, calls := &wakestest.Recorder{}, &atomic.Int32{}
			e := b.invocation(time.Time{}, armed, calls)
			defer e.Close()
			runID, err := e.Start(engine.StartRequest{Plan: planOf(t, longRead, longAgain, afterStep)})
			if err != nil {
				t.Fatal(err)
			}
			e.Wait()
			expect(t, "status", b.status(runID), store.RunCompleted)
			expect(t, "continue wakes", continues(armed), 0)
		})
	})
}

const longAgain = `{"id":"slowAgain","kind":"tool","tool":"slow","access":"read"}`
