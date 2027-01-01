package engine_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/branchrun"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

const (
	firstChild  = "both.b0.x1"
	secondChild = "both.b0.x2"
)

// unseeing is a store that cannot read the saved end of a step while it is broken.
type unseeing struct {
	store.Store
	broken atomic.Bool
}

func (s *unseeing) Step(runID, path string) (store.StepResult, error) {
	if s.broken.Load() {
		return store.StepResult{}, errBroken
	}
	return s.Store.Step(runID, path)
}

// handled runs one branch wake in its own invocation and gives what it answered.
func (b *bench) handled(armed *wakestest.Recorder, name string) error {
	b.t.Helper()
	e := b.lambda(&invoked{}, armed, "")
	defer e.Close()
	defer e.Wait()
	return e.HandleBranch(context.Background(), name)
}

// A branch in its own invocation starts no child while the ends of its siblings cannot be read. The branch stays as it
// was, and its next wake goes on: it stops when a sibling had ended the group, and runs its next child once when none
// had.
//
// @obligation AC-31
func TestAC31ABranchStartsNoChildWhileTheEndsOfItsSiblingsCannotBeRead(t *testing.T) {
	for name, tc := range map[string]struct {
		sibling string
		runs    int
		status  string
	}{
		"a sibling ended the group": {"both.b1", 0, store.RunFailed},
		"no sibling ended it":       {"", 1, store.RunCompleted},
	} {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				held, armed := &unseeing{Store: b.store}, &wakestest.Recorder{}
				b.store = held
				if tc.sibling != "" {
					b.stub.On(tc.sibling, failingTool())
				}
				runID := b.startAway(&invoked{}, armed,
					parallelOf(sequenceBranch("b0", toolBranch("x1"), toolBranch("x2")), toolBranch("b1")))
				b.stub.On(firstChild, script(func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
					b.handle(armed, branchName(b.t, runID, 1))
					held.broken.Store(true)
					return wire.ExecuteResponse{Output: map[string]any{}}, nil
				}))
				if err := b.handled(armed, branchName(b.t, runID, 0)); !errors.Is(err, errBroken) {
					b.t.Errorf("the branch answered %v", err)
				}
				expect(b.t, "runs while the ends cannot be read", b.executed(secondChild), 0)
				held.broken.Store(false)
				b.handle(armed, branchName(b.t, runID, 0))
				b.resumed(armed)
				expect(b.t, "runs of the two children", [2]int{b.executed(firstChild), b.executed(secondChild)},
					[2]int{1, tc.runs})
				expect(b.t, "status once the group joined", b.status(runID), tc.status)
			})
		})
	}
}

// A branch whose own end cannot be read is not driven, as another invocation may have ended it, and one that ends while
// the end of its sibling cannot be read wakes the group, which joins once it can.
//
// @obligation AC-31
func TestAC31ABranchWhoseEndCannotBeReadIsNotDrivenAndTheGroupStillJoins(t *testing.T) {
	inBubble(t, func(b *bench) {
		held, armed := &unseeing{Store: b.store}, &wakestest.Recorder{}
		b.store = held
		runID := b.startAway(&invoked{}, armed, parallelOf(toolBranches(2)...))
		held.broken.Store(true)
		if err := b.handled(armed, branchName(b.t, runID, 0)); !errors.Is(err, errBroken) {
			b.t.Errorf("the branch whose end cannot be read answered %v", err)
		}
		expect(b.t, "runs of the unread branch", b.executed("both.b0"), 0)
		held.broken.Store(false)
		b.handle(armed, branchName(b.t, runID, 0))
		expect(b.t, "continue wakes before the last branch", continues(armed), 0)
		b.stub.On("both.b1", script(func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			held.broken.Store(true)
			return wire.ExecuteResponse{Output: map[string]any{}}, nil
		}))
		if err := b.handled(armed, branchName(b.t, runID, 1)); !errors.Is(err, errBroken) {
			b.t.Errorf("the last branch answered %v", err)
		}
		expect(b.t, "continue wakes of the last branch", continues(armed), 1)
		held.broken.Store(false)
		b.resumed(armed)
		expect(b.t, "status", b.status(runID), store.RunCompleted)
		expect(b.t, "the group", b.stepResult(runID, branchGroup).Status, events.StatusDone)
		expect(b.t, "runs", [2]int{b.executed("both.b0"), b.executed("both.b1")}, [2]int{1, 1})
	})
}

// lambdaSweep is the sweep of another invocation: it drives each running run nobody drives.
func (b *bench) lambdaSweep(armed *wakestest.Recorder) {
	b.t.Helper()
	e := b.lambda(&invoked{}, armed, "guard_next")
	defer e.Close()
	b.sweepOnce(e)
}

// unclaiming is a store that cannot claim while it is broken.
type unclaiming struct {
	store.Store
	broken atomic.Bool
}

func (s *unclaiming) ClaimUnique(tool string, key []string, holder string) (bool, error) {
	if s.broken.Load() {
		return false, errBroken
	}
	return s.Store.ClaimUnique(tool, key, holder)
}

// A branch sent away before is not run a second time by the group that comes back while the claim of the branch cannot
// be read.
//
// @obligation AC-31
func TestAC31ABranchSentAwayRunsOnceThoughItsClaimCannotBeRead(t *testing.T) {
	inBubble(t, func(b *bench) {
		held, armed := &unclaiming{Store: b.store}, &wakestest.Recorder{}
		b.store = held
		runID := b.startAway(&invoked{}, armed, parallelOf(toolBranches(2)...))
		held.broken.Store(true)
		b.lambdaSweep(armed)
		expect(b.t, "status while the claims cannot be read", b.status(runID), store.RunRunning)
		held.broken.Store(false)
		b.handle(armed, branchName(b.t, runID, 0))
		b.handle(armed, branchName(b.t, runID, 1))
		b.lambdaSweep(armed)
		expect(b.t, "status", b.status(runID), store.RunCompleted)
		expect(b.t, "runs", [2]int{b.executed("both.b0"), b.executed("both.b1")}, [2]int{1, 1})
	})
}

// stolen is a store whose branch leases another invocation takes over after the first take.
type stolen struct {
	store.Store
	takes atomic.Int32
}

func (s *stolen) TakeLease(lease store.Lease, now time.Time) (store.Lease, bool, error) {
	if lease.Scope == branchrun.Lease && s.takes.Add(1) > 1 {
		return store.Lease{}, false, nil
	}
	return s.Store.TakeLease(lease, now)
}

// A branch cut off because it lost its lease has not failed: it saves no end, and the invocation that has the lease
// runs it.
//
// @obligation AC-31
func TestAC31ABranchThatLosesItsLeaseSavesNoEnd(t *testing.T) {
	inBubble(t, func(b *bench) {
		alive, armed := b.store, &wakestest.Recorder{}
		runID := b.startAway(&invoked{}, armed, parallelOf(toolBranches(2)...))
		b.stub.On("both.b0", script(func(ctx context.Context, _ wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			<-ctx.Done()
			return wire.ExecuteResponse{}, ctx.Err()
		}))
		b.store = &stolen{Store: alive}
		b.handle(armed, branchName(b.t, runID, 0))
		if res, err := alive.Step(runID, "both.b0"); !errors.Is(err, store.ErrNotFound) {
			b.t.Fatalf("the cut off branch saved %+v (%v)", res, err)
		}
		b.store = alive
		b.stub.On("both.b0", outputs(map[string]any{}))
		b.handle(armed, branchName(b.t, runID, 0))
		b.handle(armed, branchName(b.t, runID, 1))
		b.lambdaSweep(armed)
		expect(b.t, "status", b.status(runID), store.RunCompleted)
	})
}
