package engine_test

import (
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/branchrun"
	"github.com/baori-ai/baori/runtime/internal/engine/runlock"
	"github.com/baori-ai/baori/runtime/internal/engine/slice"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
)

// splitLambda is an engine with the invocation seam whose invocation ends at end, arming its wakes in armed.
func (b *bench) splitLambda(end time.Time, armed *wakestest.Recorder, branches *invoked) *engine.Engine {
	return engine.New(engine.Options{
		Store: b.store, Worker: b.stub, Hub: b.hub, IDs: b.ids, Logger: slog.New(slog.DiscardHandler),
		Mode: engine.ModeLive, Wakes: armed, InvocationEnd: end, Lanes: slice.Lanes{InOrder: true},
		BranchWakes: branches,
	})
}

// sequenceBranch is a sequence branch of the given children.
func sequenceBranch(id string, steps ...string) string {
	return `{"id":"` + id + `","kind":"sequence","steps":[` + strings.Join(steps, ",") + `]}`
}

// checksArmed gives the times each branch check of the named wake was armed for.
func checksArmed(armed *wakestest.Recorder, name string) []time.Time {
	found := []time.Time{}
	for _, call := range armed.Of(wakestest.VerbOnce) {
		if call.Wake.Name == name {
			found = append(found, call.Wake.At)
		}
	}
	return found
}

// W2 gap (a), AC-14 (SV-23): a branch whose wake could not be started runs in the group's own invocation, and once
// that invocation splits for time the next one enters the group again and drives the branch to its end there, so the
// run finishes and no child runs twice.
//
// @obligation SV-23
// @obligation AC-14
func TestAC14ABranchWhoseWakeCannotStartIsStillDrivenByTheParentAfterATimeSplit(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		calls := &atomic.Int32{}
		b.stub.On(quickFirst, taking(40*time.Second, calls))
		b.stub.On(quickSecond, taking(time.Second, calls))
		b.stub.On(slowInFlight, taking(70*time.Second, calls))
		armed, refused := &wakestest.Recorder{}, &invoked{fail: true}
		first := b.splitLambda(time.Now().Add(90*time.Second), armed, refused)
		runID, err := first.Start(engine.StartRequest{Plan: planOf(t, splitBranches, afterStep)})
		if err != nil {
			t.Fatal(err)
		}
		first.Wait()
		first.Close()
		expect(t, "status as the first invocation ends", b.status(runID), store.RunRunning)
		expect(t, "the quick branch's second child before the split", b.executed(quickSecond), 0)
		next := b.splitLambda(time.Now().Add(15*time.Minute), armed, refused)
		if err := next.ResumeLapsed(); err != nil {
			t.Fatal(err)
		}
		next.Wait()
		next.Close()
		expect(t, "status once the parent drove the branch", b.status(runID), store.RunCompleted)
		expect(t, "runs of each quick child", [2]int{b.executed(quickFirst), b.executed(quickSecond)}, [2]int{1, 1})
		expect(t, "runs of the slow branch", b.executed(slowInFlight), 1)
	})
}

// W2 gap (b), AC-14 (SV-23): when every delivery of a branch wake crashed, the branch's keyed check, armed by the
// branch wake's own name past three deliveries at the invocation ceiling, drives the branch with no saved end to its
// end once its lapsed lease is free, and the group joins; the check firing again changes nothing.
//
// @obligation SV-23
// @obligation AC-14
func TestAC14ABranchWhoseEveryDeliveryCrashedIsDrivenByItsKeyedCheckOnce(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		armed, started := &wakestest.Recorder{}, time.Now()
		runID := b.startAway(&invoked{}, armed, parallelOf(toolBranches(2)...), afterStep)
		name := branchName(t, runID, 0)
		checks := checksArmed(armed, name)
		expect(t, "branch checks armed", len(checks), 1)
		expect(t, "the branch check armed past the deliveries", checks[0].Equal(started.Add(branchrun.CheckAfter)), true)
		crashed := store.Lease{Scope: branchrun.Lease, Key: name, Holder: "crashed", Until: started.Add(runlock.Term)}
		if _, _, err := b.store.TakeLease(crashed, started); err != nil {
			t.Fatal(err)
		}
		b.handle(armed, branchName(t, runID, 1))
		pass(branchrun.CheckAfter)
		b.handle(armed, name)
		b.handle(armed, name)
		expect(t, "runs of the branch whose deliveries crashed", b.executed("both.b0"), 1)
		expect(t, "the branch's end", b.stepResult(runID, "both.b0").Status, events.StatusDone)
		expect(t, "continue wakes", continues(armed), 1)
		b.resumed(armed)
		expect(t, "status once the group joined", b.status(runID), store.RunCompleted)
	})
}

// W2 gap (c), AC-14 (SV-23): a required failure of a sibling in its own invocation stops a sequence branch at its
// next child, with the child in flight ending first, and the group fails with the sibling's failure.
//
// @obligation SV-23
// @obligation AC-14
func TestAC14ARequiredSiblingFailureStopsASequenceBranchAtItsNextChild(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		armed := &wakestest.Recorder{}
		b.stub.On("both.b1", failingTool())
		runID := b.startAway(&invoked{}, armed,
			parallelOf(sequenceBranch("b0", toolBranch("x1"), toolBranch("x2")), toolBranch("b1")))
		b.handleOnCall(armed, "both.b0.x1", branchName(t, runID, 1))
		b.handle(armed, branchName(t, runID, 0))
		expect(t, "runs of the child in flight and the next", [2]int{b.executed("both.b0.x1"), b.executed("both.b0.x2")},
			[2]int{1, 0})
		b.resumed(armed)
		expect(t, "status once the group ended", b.status(runID), store.RunFailed)
		expect(t, "the group's failure", b.stepResult(runID, branchGroup).Error, brokenMessage)
	})
}
