package engine_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/controls"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const (
	askTwice = `{"id":"both","kind":"parallel","steps":[` +
		`{"id":"one","kind":"approval","approvers":["lead"],"via":{"email":true}},` +
		`{"id":"two","kind":"approval","approvers":["lead"],"via":{"email":true}}]}`
	thenSend = `{"id":"send","kind":"tool","tool":"send","access":"read"}`
)

// swept does two sweeps, each ended before the next.
func swept(t *testing.T, e *engine.Engine) {
	t.Helper()
	for range 2 {
		if err := e.ResumeLapsed(); err != nil {
			t.Fatal(err)
		}
		e.Wait()
	}
}

// told counts the events of a name on a run.
func (b *bench) told(runID, name string) int {
	b.t.Helper()
	count := 0
	for _, e := range b.events(runID) {
		if e.Name == name {
			count++
		}
	}
	return count
}

// settledInStoreOnly answers one approval of a run in the store alone, as a guard
// that dies before the run hears of either.
func (b *bench) settledInStoreOnly(runID string) {
	b.t.Helper()
	pending, err := b.store.PendingApprovals()
	if err != nil || len(pending) != 2 || pending[0].RunID != runID {
		b.t.Fatalf("want two approvals waiting, got %v %v", pending, err)
	}
	for _, approval := range pending {
		_, err := b.store.AnswerApproval(approval.ID, store.Answer{
			By: leadSlot, Decision: store.ApprovalApproved, Via: emailField, Revision: 1,
		})
		if err != nil {
			b.t.Fatal(err)
		}
	}
}

// An answer the store took and the run never heard of is written on the run once by a sweep, and the run goes on to its
// end once. Under a pause it waits.
//
// @obligation AC-105
func TestAC105AnAnswerTheRunNeverHeardOfIsWrittenOnceByTheNextSweepAndNotUnderAPause(t *testing.T) {
	b := newBench(t)
	b.engine.Close()
	service, err := controls.New(b.store, scheduler.SystemClock{})
	if err != nil {
		t.Fatal(err)
	}
	e := engine.New(engine.Options{Store: b.store, Worker: b.stub, Hub: b.hub, IDs: b.ids, Controls: service})
	b.engine = e
	defer e.Close()
	runID := b.runToRest(planOf(t, askTwice, thenSend), map[string]any{})
	b.settledInStoreOnly(runID)
	apply := func(action string) {
		if _, err := service.Apply(controls.Request{Action: action, Who: "sara", Revision: -1}); err != nil {
			t.Fatal(err)
		}
	}
	apply(store.ControlPause)
	if swept(t, e); b.status(runID) != store.RunWaiting {
		t.Fatalf("under a pause the run is %s", b.status(runID))
	}
	apply(store.ControlUnpause)
	swept(t, e)
	if got := b.status(runID); got != store.RunCompleted || b.told(runID, events.NameApprovalAnswered) != 2 ||
		len(b.stub.CallsTo("/execute", "send")) != 1 {
		t.Fatalf("the run is %s after %d answers and %v", got, b.told(runID, events.NameApprovalAnswered), b.stub.Calls())
	}
}

// An approval past its deadline in the store alone stops its run at the next sweep.
//
// @obligation AC-105
func TestAC105ADeadlineTheRunNeverHeardOfStopsItAtTheNextSweep(t *testing.T) {
	b := newBench(t)
	defer b.engine.Close()
	runID := b.runToRest(planOf(t, `{"id":"ask","kind":"approval","approvers":["lead"],"via":{"email":true}}`, thenSend),
		map[string]any{})
	pending, err := b.store.PendingApprovals()
	if err != nil || len(pending) != 1 {
		t.Fatal(pending, err)
	}
	if _, closed, err := b.store.CloseApproval(pending[0].ID); err != nil || !closed {
		t.Fatal(closed, err)
	}
	if swept(t, b.engine); b.status(runID) != store.RunStopped || len(b.stub.CallsTo("/execute", "send")) != 0 {
		t.Fatalf("the run is %s after %v", b.status(runID), b.stub.Calls())
	}
}

// An engine told which runs are another version's drives none of them, also when nobody took the run off its hands.
//
// @obligation AC-105
func TestAC105TheEngineItselfRefusesToDriveARunOfAnotherVersion(t *testing.T) {
	b := newBench(t)
	defer b.engine.Close()
	runID := b.runToRest(planOf(t, `{"id":"ask","kind":"approval","approvers":["lead"],"via":{"email":true}}`, thenSend),
		map[string]any{})
	b.engine.KeepTo(func(run store.Run) bool { return run.ID == runID })
	b.engine.Resume(runID)
	b.engine.Wait()
	b.answerOnly(1, store.Answer{By: leadSlot, Decision: store.ApprovalApproved, Via: emailField, Revision: 1})
	if got := b.status(runID); got != store.RunWaiting || len(b.stub.CallsTo("/execute", "send")) != 0 {
		t.Fatalf("the run is %s after %v", got, b.stub.Calls())
	}
}

// answerOnly answers the oldest approval of so many waiting and waits for what follows.
func (b *bench) answerOnly(waiting int, answer store.Answer) {
	b.t.Helper()
	pending, err := b.store.PendingApprovals()
	if err != nil || len(pending) != waiting {
		b.t.Fatalf("want %d approvals waiting, got %v %v", waiting, pending, err)
	}
	if _, err := b.engine.Answer(pending[0].ID, answer); err != nil {
		b.t.Fatal(err)
	}
	b.engine.Wait()
}
