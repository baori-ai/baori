package engine

import (
	"context"
	"log/slog"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

// claimingStore holds every in-parent claim at the barrier, so the parent keeping a branch and the branch's check
// reading it reach the claim at once.
type claimingStore struct {
	store.Store
	at *barrier
}

func (s claimingStore) ClaimUnique(scope string, key []string, holder string) (bool, error) {
	if scope == "branch:parent" {
		s.at.meet()
	}
	return s.Store.ClaimUnique(scope, key, holder)
}

// enteredRun saves run-a with its parallel group of two read tool branches entered, as a parent drive leaves it.
func enteredRun(t *testing.T, held store.Store) {
	t.Helper()
	body := `{"plan":1,"agent":"demo","version":"1.0.0","input":{},"steps":[{"id":"both","kind":"parallel","steps":[` +
		`{"id":"b0","kind":"tool","tool":"t","access":"read"},{"id":"b1","kind":"tool","tool":"t","access":"read"}]}]}`
	if err := held.CreateRun(store.Run{ID: "run-a", Status: store.RunRunning, Plan: []byte(body)}); err != nil {
		t.Fatal(err)
	}
	if err := held.SaveStep("run-a", "both", store.StepResult{Status: store.StepRunning, Attempt: 1}); err != nil {
		t.Fatal(err)
	}
}

// W2 gap (a), AC-14 (SV-23): a parent keeping a branch whose wake did not start, and that branch's keyed check firing
// at the same moment, never both drive it and never leave it to neither: exactly one of them owns the branch.
//
// @obligation SV-23
// @obligation AC-14
func TestAC14AParentKeepingABranchAndItsCheckAtOnceLeaveExactlyOneDriver(t *testing.T) {
	rc := newRacing()
	enteredRun(t, rc.held)
	meeting := claimingStore{Store: rc.held, at: newBarrier()}
	parent := New(Options{
		Store: meeting, Worker: rc.stub, Hub: events.NewHub(), Mode: ModeLive, Wakes: rc.armed,
		BranchWakes: &countingInvoker{refuse: true}, Clock: stillClock{}, Logger: slog.New(slog.DiscardHandler),
	})
	defer parent.Close()
	check := rc.engine(meeting)
	defer check.Close()
	var away []bool
	var both sync.WaitGroup
	both.Go(func() { away = awayOf(t, parent) })
	both.Go(func() {
		if err := check.HandleBranch(context.Background(), branchWake(t, "run-a", "both", 0)); err != nil {
			t.Error(err)
		}
		check.Wait()
	})
	both.Wait()
	keptByParent := !away[0]
	drivenByCheck := len(rc.stub.CallsTo(workertest.EndpointExecute, "both.b0")) == 1
	if keptByParent == drivenByCheck {
		t.Errorf("kept by the parent %v and driven by its check %v, want exactly one", keptByParent, drivenByCheck)
	}
}
