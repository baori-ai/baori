package engine_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/runlock"
	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/engine/waitdue"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/storetest"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

// errSaveLost is the store failure the first save of the event's result meets.
var errSaveLost = errors.New("the run database did not answer")

// lostSave is a run database whose first save of the waitFor step as done fails, after the arrival claimed the step,
// as an invocation that dies between the claim and the save leaves it. Once gated, it holds the next two waitFor
// claims until both have come, so a retried arrival and the deadline both read the step still waiting.
type lostSave struct {
	store.Store
	failed  atomic.Bool
	gated   atomic.Bool
	claims  atomic.Int32
	arrived sync.WaitGroup
}

func newLostSave(s store.Store) *lostSave {
	l := &lostSave{Store: s}
	l.arrived.Add(2)
	return l
}

func (l *lostSave) SaveStep(runID, path string, res store.StepResult) error {
	if path == replyPath && res.Status == events.StatusDone && l.failed.CompareAndSwap(false, true) {
		return errSaveLost
	}
	return l.Store.SaveStep(runID, path, res)
}

func (l *lostSave) ClaimUnique(tool string, key []string, opID string) (bool, error) {
	if tool == stepplan.WaitClaimTool && l.gated.Load() && l.claims.Add(1) <= 2 {
		l.arrived.Done()
		l.arrived.Wait()
	}
	return l.Store.ClaimUnique(tool, key, opID)
}

// lostRun is a run parked at a waitFor step whose first arrival claimed it and failed to save.
type lostRun struct {
	store  *lostSave
	clock  *standing
	engine *engine.Engine
	armed  *wakestest.Recorder
	runID  string
	wake   wakes.Wake
}

func lostArrival(t *testing.T) lostRun {
	t.Helper()
	l := lostRun{
		store: newLostSave(storetest.Open(t)), clock: &standing{at: time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)},
		armed: &wakestest.Recorder{},
	}
	l.engine = raceEngine(l.store, l.clock, workertest.New(), l.armed)
	t.Cleanup(l.engine.Close)
	runID, err := l.engine.Start(engine.StartRequest{Plan: planOf(t, waitFor, afterStep)})
	if err != nil {
		t.Fatalf("starting: %v", err)
	}
	l.engine.Wait()
	l.runID, l.wake = runID, deadlineWakes(l.armed)[0]
	if _, err := l.engine.Deliver(engine.Delivery{Event: eventNam, RunID: runID}); !errors.Is(err, errSaveLost) {
		t.Fatalf("the first arrival gave %v, want the lost save", err)
	}
	l.engine.Wait()
	return l
}

func (l lostRun) reply(t *testing.T) (store.Run, store.StepResult) {
	t.Helper()
	run, steps, err := l.store.LoadRun(l.runID)
	if err != nil {
		t.Fatal(err)
	}
	for _, res := range steps {
		if res.Path == replyPath {
			return run, res
		}
	}
	return run, store.StepResult{}
}

// @obligation AC-35
// @obligation AC-39
func TestAC39ARetryOfAnArrivalWhoseSaveFailedClaimsAgainAndEndsTheStep(t *testing.T) {
	l := lostArrival(t)
	got, err := l.engine.Deliver(engine.Delivery{Event: eventNam, RunID: l.runID})
	l.engine.Wait()
	if err != nil || got.Taken != 1 {
		t.Fatalf("the retry gave %+v, %v, want it taken", got, err)
	}
	run, reply := l.reply(t)
	expect(t, "the step took the event", reply.Status, events.StatusDone)
	expect(t, "run status", run.Status, store.RunCompleted)
}

// @obligation AC-36
// @obligation AC-39
func TestAC36ADeadlineThatLosesToAnArrivalThatNeverSavedChecksAgainAndEndsTheStepOnce(t *testing.T) {
	l := lostArrival(t)
	l.clock.set(l.wake.At.Add(time.Second))
	if err := l.engine.WaitDue(context.Background(), l.wake.Name); err != nil {
		t.Fatal(err)
	}
	l.engine.Wait()
	armed := deadlineWakes(l.armed)
	expect(t, "deadline wakes armed", len(armed), 2)
	expect(t, "the check is armed again under the same name", armed[1].Name, l.wake.Name)
	expect(t, "one run lock term after the deadline", armed[1].At.Equal(l.wake.At.Add(runlock.Term)), true)
	if _, reply := l.reply(t); reply.Status != events.StatusWaiting {
		t.Fatalf("the step is %s before the second check, want still waiting", reply.Status)
	}
	l.clock.set(armed[1].At)
	if err := l.engine.WaitDue(context.Background(), l.wake.Name); err != nil {
		t.Fatal(err)
	}
	l.engine.Wait()
	run, reply := l.reply(t)
	expect(t, "the step expired", reply.Expired, true)
	expect(t, "run status", run.Status, store.RunStopped)
	_, err := l.engine.Deliver(engine.Delivery{Event: eventNam, RunID: l.runID})
	expect(t, "a retry of the event is refused as expired", errors.Is(err, waitdue.ErrExpired), true)
}

// @obligation AC-39
func TestAC39ARetriedArrivalAndADeadlineWritingAtOnceEndTheStepByTheEventEveryTime(t *testing.T) {
	for round := range raceRounds {
		t.Run(fmt.Sprintf("round %d", round), func(t *testing.T) {
			l := lostArrival(t)
			other := raceEngine(l.store, l.clock, workertest.New(), l.armed)
			t.Cleanup(other.Close)
			l.store.gated.Store(true)
			l.clock.set(l.wake.At.Add(time.Second))
			var deadline, arrival error
			var both sync.WaitGroup
			both.Add(2)
			go func() {
				defer both.Done()
				deadline = l.engine.WaitDue(context.Background(), l.wake.Name)
			}()
			go func() {
				defer both.Done()
				_, arrival = other.Deliver(engine.Delivery{Event: eventNam, RunID: l.runID})
			}()
			both.Wait()
			l.engine.Wait()
			other.Wait()
			if deadline != nil || arrival != nil {
				t.Fatalf("the deadline gave %v and the retried arrival %v", deadline, arrival)
			}
			run, reply := l.reply(t)
			expect(t, "the step took the event", reply.Status, events.StatusDone)
			expect(t, "run status", run.Status, store.RunCompleted)
		})
	}
}
