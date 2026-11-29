package engine_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/runlock"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const branchGroup = "both"

// invoked is the invocation seam as Lambda's async self-invoke is to the engine: it keeps every branch wake started.
type invoked struct {
	mu    sync.Mutex
	wakes []wakes.Wake
	fail  bool
}

func (i *invoked) Invoke(_ context.Context, wake wakes.Wake) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.fail {
		return errors.New("the invoke was refused")
	}
	i.wakes = append(i.wakes, wake)
	return nil
}

func (i *invoked) names() []string {
	i.mu.Lock()
	defer i.mu.Unlock()
	names := []string{}
	for _, wake := range i.wakes {
		names = append(names, wake.Name)
	}
	return names
}

// lambda is an engine on the bench's store with the invocation seam, arming its continue wakes in armed. Given a
// holder it takes run leases as that guard process.
func (b *bench) lambda(branches *invoked, armed *wakestest.Recorder, holder string) *engine.Engine {
	options := engine.Options{
		Store: b.store, Worker: b.stub, Hub: b.hub, IDs: b.ids, Logger: discardLogger(), Mode: engine.ModeLive,
		Wakes: armed, BranchWakes: branches,
	}
	if holder != "" {
		options.Leases = &runlock.Leases{Store: b.store, Holder: holder, Clock: scheduler.SystemClock{}}
	}
	return engine.New(options)
}

func toolBranch(id string) string {
	return `{"id":"` + id + `","kind":"tool","tool":"t","access":"read"}`
}

func agentBranch(id string, steps ...string) string {
	return `{"id":"` + id + `","kind":"agent","agent":"` + id + `","plan":{"plan":1,"agent":"` + id +
		`","version":"1.0.0","steps":[` + strings.Join(steps, ",") + `]}}`
}

func parallelOf(branches ...string) string {
	return `{"id":"` + branchGroup + `","kind":"parallel","steps":[` + strings.Join(branches, ",") + `]}`
}

func toolBranches(count int) []string {
	found := []string{}
	for i := range count {
		found = append(found, toolBranch(fmt.Sprintf("b%d", i)))
	}
	return found
}

// startAway starts the plan on a fresh lambda engine, waits for its drive and gives the run.
func (b *bench) startAway(branches *invoked, armed *wakestest.Recorder, steps ...string) string {
	b.t.Helper()
	parent := b.lambda(branches, armed, "guard_parent")
	defer parent.Close()
	runID, err := parent.Start(engine.StartRequest{Plan: planOf(b.t, steps...)})
	if err != nil {
		b.t.Fatal(err)
	}
	parent.Wait()
	return runID
}

// handle runs one branch wake in its own invocation: a fresh engine on the same store, as guard wake is.
func (b *bench) handle(armed *wakestest.Recorder, name string) {
	b.t.Helper()
	e := b.lambda(&invoked{}, armed, "")
	defer e.Close()
	if err := e.HandleBranch(context.Background(), name); err != nil {
		b.t.Fatal(err)
	}
	e.Wait()
}

// wakeTime is when the tests arm a branch wake; a branch wake's name does not carry it.
func wakeTime() time.Time {
	return time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
}

func branchName(t *testing.T, runID string, branch int) string {
	t.Helper()
	wake, err := wakes.ForBranch(wakes.BranchKey{Run: runID, Group: branchGroup, Branch: branch}, wakeTime())
	if err != nil {
		t.Fatal(err)
	}
	return wake.Name
}

func failingTool() workertest.Script {
	return script(func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
		return wire.ExecuteResponse{}, &wire.CallError{Message: brokenMessage}
	})
}

// handleOnCall runs a branch wake in another invocation while the step it scripts is in flight.
func (b *bench) handleOnCall(armed *wakestest.Recorder, path, name string) {
	b.stub.On(path, script(func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
		b.handle(armed, name)
		return wire.ExecuteResponse{Output: map[string]any{}}, nil
	}))
}

// AC-11 (SV-21): with the invocation seam each branch without a saved end is armed as its own keyed branch wake, no
// branch runs in the parent, and the parent pauses running with its run lease freed.
//
// @obligation SV-21
// @obligation AC-11
func TestAC11EachBranchIsArmedAsItsOwnBranchWakeAndTheParentPausesWithItsLeaseFreed(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		branches, armed := &invoked{}, &wakestest.Recorder{}
		runID := b.startAway(branches, armed, append([]string{parallelOf(toolBranches(3)...)}, afterStep)...)
		want := []string{branchName(t, runID, 0), branchName(t, runID, 1), branchName(t, runID, 2)}
		expect(t, "branch wakes", strings.Join(branches.names(), ","), strings.Join(want, ","))
		expect(t, "branches run in the parent", b.executed("both.b0")+b.executed("both.b1")+b.executed("both.b2"), 0)
		expect(t, "status as the parent pauses", b.status(runID), store.RunRunning)
		_, held, err := b.store.HeldLease(store.LeaseRun, runID, time.Now())
		expect(t, "the parent's run lease held", held || err != nil, false)
		expect(t, "continue wakes armed by the parent", continues(armed), 0)
	})
}

// AC-12 (SV-21): one branch keeps today's path, sixteen all become branch wakes, and of seventeen the seventeenth
// runs in the parent's own invocation.
//
// @obligation SV-21
// @obligation AC-12
func TestAC12OneBranchStaysSixteenGoAwayAndTheSeventeenthRunsInTheParent(t *testing.T) {
	for _, row := range []struct{ branches, away int }{{1, 0}, {16, 16}, {17, 16}} {
		inBubble(t, func(b *bench) {
			branches := &invoked{}
			runID := b.startAway(branches, &wakestest.Recorder{}, parallelOf(toolBranches(row.branches)...))
			expect(b.t, fmt.Sprintf("branch wakes of %d", row.branches), len(branches.names()), row.away)
			last := fmt.Sprintf("both.b%d", row.branches-1)
			expect(b.t, fmt.Sprintf("runs of the last of %d in the parent", row.branches), b.executed(last),
				map[bool]int{true: 1, false: 0}[row.branches != 16])
			if row.branches == 1 {
				expect(b.t, "status of one branch", b.status(runID), store.RunCompleted)
			}
		})
	}
}

// AC-13 (SV-22): each branch invocation drives only its own child and saves its end once; only the last to end arms
// the continue wake, once; the resumed group never runs a finished branch again and the run goes on after it.
//
// @obligation SV-22
// @obligation AC-13
func TestAC13ABranchInvocationDrivesOnlyItsOwnChildAndTheLastToEndArmsOneContinueWake(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		armed := &wakestest.Recorder{}
		runID := b.startAway(&invoked{}, armed, parallelOf(toolBranches(3)...), afterStep)
		b.handle(armed, branchName(t, runID, 2))
		expect(t, "runs after the third branch's invocation", [3]int{
			b.executed("both.b0"), b.executed("both.b1"), b.executed("both.b2"),
		}, [3]int{0, 0, 1})
		expect(t, "continue wakes before the last branch ended", continues(armed), 0)
		b.handle(armed, branchName(t, runID, 0))
		b.handle(armed, branchName(t, runID, 1))
		expect(t, "continue wakes once every branch ended", continues(armed), 1)
		expect(t, "the second branch's end", b.stepResult(runID, "both.b1").Status, "done")
		b.resumed(armed)
		expect(t, "status in the continued invocation", b.status(runID), store.RunCompleted)
		expect(t, "runs over every invocation", [3]int{
			b.executed("both.b0"), b.executed("both.b1"), b.executed("both.b2"),
		}, [3]int{1, 1, 1})
		expect(t, "the step after the group", b.stepResult(runID, "after").Status, "done")
	})
}

// AC-14 (SV-23): a branch wake delivered again after its branch ended runs nothing and arms nothing.
//
// @obligation SV-23
// @obligation AC-14
func TestAC14ADuplicateBranchWakeChangesNothing(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		armed := &wakestest.Recorder{}
		runID := b.startAway(&invoked{}, armed, parallelOf(toolBranches(2)...))
		b.handle(armed, branchName(t, runID, 0))
		b.handle(armed, branchName(t, runID, 1))
		b.handle(armed, branchName(t, runID, 0))
		b.handle(armed, branchName(t, runID, 1))
		expect(t, "runs after duplicate wakes", b.executed("both.b0")+b.executed("both.b1"), 2)
		expect(t, "continue wakes after duplicate wakes", continues(armed), 1)
	})
}

// AC-14 (SV-23): a required branch failure stops the sibling in its own invocation at its next child boundary, its
// child in flight ending first, and the group fails with the failure.
//
// @obligation SV-23
// @obligation AC-14
func TestAC14ARequiredBranchFailureStopsItsSiblingAtTheNextChildBoundaryAndFailsTheGroup(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		armed := &wakestest.Recorder{}
		b.stub.On("both.b1", failingTool())
		runID := b.startAway(&invoked{}, armed,
			parallelOf(agentBranch("b0", toolBranch("x1"), toolBranch("x2")), toolBranch("b1")))
		b.handleOnCall(armed, "both.b0.x1", branchName(t, runID, 1))
		b.handle(armed, branchName(t, runID, 0))
		expect(t, "runs of the child in flight and the next", [2]int{b.executed("both.b0.x1"), b.executed("both.b0.x2")},
			[2]int{1, 0})
		expect(t, "continue wakes", continues(armed), 1)
		b.resumed(armed)
		expect(t, "status once the group ended", b.status(runID), store.RunFailed)
		expect(t, "the group's failure", b.stepResult(runID, branchGroup).Error, brokenMessage)
	})
}

// AC-14 (SV-23): a branch holding a gate runs in the parent and is not cancelled by a sibling that failed in its own
// invocation; the group still fails with that failure.
//
// @obligation SV-23
// @obligation AC-14
func TestAC14AGateHolderIsNotCancelledByABranchThatFailedAway(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		branches, armed := &invoked{}, &wakestest.Recorder{}
		b.stub.On("both.b0", failingTool())
		b.stub.On("both.keeper.check", workertest.Script{
			Condition: func(wire.ConditionRequest) (wire.ConditionResponse, error) {
				return wire.ConditionResponse{Result: true}, nil
			},
		})
		runIDs := make(chan string, 1)
		b.stub.On("both.keeper.k1", script(func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			b.handle(armed, branchName(t, <-runIDs, 0))
			return wire.ExecuteResponse{Output: map[string]any{}}, nil
		}))
		parent := b.lambda(branches, armed, "")
		defer parent.Close()
		keeper := agentBranch("keeper", toolBranch("k1"), checkedGate+`}`, toolBranch("k2"))
		started, err := parent.Start(engine.StartRequest{Plan: planOf(t, parallelOf(toolBranch("b0"), keeper))})
		if err != nil {
			t.Fatal(err)
		}
		runIDs <- started
		parent.Wait()
		expect(t, "branch wakes", len(branches.names()), 1)
		expect(t, "runs of the gate holder's step after the failure", b.executed("both.keeper.k2"), 1)
		expect(t, "the gate holder's end", b.stepResult(started, "both.keeper").Status, "done")
		expect(t, "status once the group ended", b.status(started), store.RunFailed)
	})
}
