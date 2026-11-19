package engine_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/checkback"
	"github.com/baori-ai/baori/runtime/internal/engine/slowtool"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/tickets"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

// checkedSlow is a slow step that checks back every 5 minutes, its ticket open 2 hours.
func checkedSlow() string {
	return `{"id":"verify","kind":"tool","tool":"verify","access":"read","slow":true,"deadline":"2h","checkBack":"5m",` +
		verifyOutput + `}`
}

// checksAnswer scripts the check to say not ready until ready is set, then to give the answer; it counts the checks
// and keeps the ticket each carried.
func checksAnswer(b *bench, ready *atomic.Bool, checks *atomic.Int64, seen *atomic.Value) {
	stub := b.stub
	stub.On("verify", workertest.Script{
		Execute: parksScript(),
		Check: func(req wire.CheckRequest) (wire.CheckResponse, error) {
			checks.Add(1)
			if req.Ticket != nil {
				seen.Store(req.Ticket.URL)
			}
			if !ready.Load() {
				return wire.CheckResponse{}, nil
			}
			return wire.CheckResponse{Ready: true, Output: map[string]any{verifiedField: true}}, nil
		},
	})
}

func parksScript() func(ctx context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
	return func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
		return wire.ExecuteResponse{Parked: true}, nil
	}
}

func checkAt(t *testing.T, b *bench, runID string) time.Time {
	t.Helper()
	at, ok := checkback.At(b.stepResult(runID, verifyStep))
	if !ok {
		t.Fatalf("the step has no next reminder: %+v", b.stepResult(runID, verifyStep))
	}
	return at
}

func TestAC28AC33AReminderThatFindsNothingArmsExactlyOneNextAndTheRunShowsWaiting(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		e := b.slowEngine()
		defer e.Close()
		var ready atomic.Bool
		var checks atomic.Int64
		var seen atomic.Value
		checksAnswer(b, &ready, &checks, &seen)
		runID, _ := e.Start(engine.StartRequest{Plan: planOf(t, checkedSlow())})
		e.Wait()
		first := checkAt(t, b, runID)
		pass(time.Until(first) + slowtool.Grace + time.Second)
		expireNow(t, e)
		next := checkAt(t, b, runID)
		expect(t, "checks", checks.Load(), int64(1))
		expect(t, "status", b.status(runID), store.RunWaiting)
		expect(t, "the next reminder", next.Sub(first) >= 5*time.Minute, true)
		expect(t, "the run's next sweep", b.run(runID).Deadline.Equal(next), true)
		expireNow(t, e)
		expect(t, "checks after a second sweep before the next reminder", checks.Load(), int64(1))
		ready.Store(true)
		pass(time.Until(next) + slowtool.Grace + time.Second)
		expireNow(t, e)
		e.Wait()
		expect(t, "status", b.status(runID), store.RunCompleted)
		expireNow(t, e)
		expect(t, "checks after the run resumed", checks.Load(), int64(2))
		expect(t, "the check got the step's ticket", seen.Load() != "", true)
	})
}

func TestAC31ATicketAndACheckBackThatBothAnswerResumeTheStepOnce(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		e := b.slowEngine()
		defer e.Close()
		var ready atomic.Bool
		var checks atomic.Int64
		var seen atomic.Value
		ready.Store(true)
		checksAnswer(b, &ready, &checks, &seen)
		runID, _ := e.Start(engine.StartRequest{Plan: planOf(t, checkedSlow(), afterStep)})
		e.Wait()
		ref := tickets.Ref{RunID: runID, Path: verifyStep, Attempt: 1}
		if first, err := e.AnswerTicket(ref, map[string]any{verifiedField: true}); !first || err != nil {
			t.Fatalf("the ticket answer gave %v %v", first, err)
		}
		e.Wait()
		pass(5*time.Minute + slowtool.Grace + time.Second)
		expireNow(t, e)
		expect(t, "status", b.status(runID), store.RunCompleted)
		expect(t, "the next step ran", len(b.stub.CallsTo(workertest.EndpointExecute, "after")), 1)
		expect(t, "checks of a step the ticket ended", checks.Load(), int64(0))
	})
}

func TestAC30NoReminderIsArmedAtOrPastTheDeadline(t *testing.T) {
	deadline := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	if _, ok := checkback.Next(deadline.Add(-5*time.Minute), 5*time.Minute, deadline); ok {
		t.Error("a reminder at the deadline was armed")
	}
	if at, ok := checkback.Next(deadline.Add(-6*time.Minute), 5*time.Minute, deadline); !ok || !at.Before(deadline) {
		t.Errorf("a reminder before the deadline was not armed: %v %v", at, ok)
	}
}

// keyedReads counts the whole-run loads and the keyed step reads a store is asked for.
type keyedReads struct {
	store.Store
	loads, steps atomic.Int64
}

func (k *keyedReads) LoadRun(runID string) (store.Run, []store.StepResult, error) {
	k.loads.Add(1)
	return k.Store.LoadRun(runID)
}

func (k *keyedReads) Step(runID, path string) (store.StepResult, error) {
	k.steps.Add(1)
	return k.Store.Step(runID, path)
}

func TestAC32AReminderWakeMakesOneKeyedReadOfItsStepAndNeverLoadsTheRun(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		counted := &keyedReads{Store: b.store}
		b.store = counted
		e := b.slowEngine()
		defer e.Close()
		var ready atomic.Bool
		var checks atomic.Int64
		var seen atomic.Value
		checksAnswer(b, &ready, &checks, &seen)
		runID, _ := e.Start(engine.StartRequest{Plan: planOf(t, checkedSlow())})
		e.Wait()
		first := checkAt(t, b, runID)
		key := wakes.StepKey{Run: runID, Path: verifyStep, Attempt: 1}
		pass(time.Until(first) + slowtool.Grace + time.Second)
		counted.loads.Store(0)
		counted.steps.Store(0)
		if err := e.Remind(wakes.StepKey{Run: runID, Path: verifyStep, Attempt: 2}); err != nil {
			t.Fatal(err)
		}
		expect(t, "checks of another attempt", checks.Load(), int64(0))
		counted.steps.Store(0)
		if err := e.Remind(key); err != nil {
			t.Fatal(err)
		}
		expect(t, "keyed step reads", counted.steps.Load(), int64(1))
		expect(t, "whole-run loads", counted.loads.Load(), int64(0))
		expect(t, "checks", checks.Load(), int64(1))
		expect(t, "the next reminder", checkAt(t, b, runID).Sub(first) >= 5*time.Minute, true)
		ready.Store(true)
		pass(time.Until(checkAt(t, b, runID)) + slowtool.Grace + time.Second)
		if err := e.Remind(key); err != nil {
			t.Fatal(err)
		}
		e.Wait()
		expect(t, "status", b.status(runID), store.RunCompleted)
		if err := e.Remind(wakes.StepKey{Run: "run_gone", Path: verifyStep, Attempt: 1}); err != nil {
			t.Errorf("a reminder of a run that is gone gave %v", err)
		}
	})
}
