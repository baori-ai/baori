package branchrun_test

import (
	"context"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/branchrun"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

func TestOnlyABranchOfStepsThatNeverPauseIsPlain(t *testing.T) {
	plain := map[string]plan.Step{
		"a read tool": read("r"),
		"a sequence of code and a read tool": {ID: "s", Kind: plan.KindSequence, Steps: []plan.Step{
			{ID: "c", Kind: plan.KindCode}, read("r"),
		}},
	}
	for name, s := range plain {
		if !branchrun.Plain(&s) {
			t.Errorf("%s is not plain", name)
		}
	}
	held := map[string]plan.Step{
		"a write tool": {ID: "w", Kind: plan.KindTool, Access: "write"},
		"a slow tool":  {ID: "t", Kind: plan.KindTool, Access: "read", Slow: true},
		"an approval":  {ID: "s", Kind: plan.KindSequence, Steps: []plan.Step{{ID: "a", Kind: plan.KindApproval}}},
	}
	for name, s := range held {
		if branchrun.Plain(&s) {
			t.Errorf("%s is plain", name)
		}
	}
}

func TestOnlyAGroupHeldBySequencesAloneSplitsAwayWhereTheSeamIsPresent(t *testing.T) {
	top := &plan.Plan{Steps: []plan.Step{
		{ID: "seq", Kind: plan.KindSequence, Steps: []plan.Step{{ID: both, Kind: plan.KindParallel}}},
		{ID: "outer", Kind: plan.KindParallel, Steps: []plan.Step{{ID: "inner", Kind: plan.KindParallel}}},
	}}
	if !branchrun.SplitsAway(top, "seq.both", true) {
		t.Error("a group in a sequence does not split away")
	}
	for name, path := range map[string]string{"a loop item": "loop/1.both", "a group": "outer.inner"} {
		if branchrun.SplitsAway(top, path, true) {
			t.Errorf("a group under %s splits away", name)
		}
	}
	if branchrun.SplitsAway(top, "seq.both", false) {
		t.Error("a group splits away with no seam")
	}
}

func TestABranchEndsItsGroupWhenItStoppedOrFailedWithNothingToCarryIt(t *testing.T) {
	bare, optional := &plan.Step{}, &plan.Step{Optional: true}
	continues := &plan.Step{Otherwise: &plan.FailureAction{Action: plan.ActionContinue}}
	cases := []struct {
		name string
		step *plan.Step
		res  string
		ends bool
	}{
		{"stopped", optional, events.StatusStopped, true},
		{"failed", bare, events.StatusFailed, true},
		{"refused", bare, store.StepRefused, true},
		{"failed but optional", optional, events.StatusFailed, false},
		{"failed but continuing", continues, events.StatusFailed, false},
		{"done", bare, events.StatusDone, false},
	}
	for _, c := range cases {
		if got := branchrun.EndsGroup(c.step, store.StepResult{Status: c.res}); got != c.ends {
			t.Errorf("%s ends the group: %v, want %v", c.name, got, c.ends)
		}
	}
}

func TestAStepIsEndedOnceItsEndIsSavedHereOrInTheStore(t *testing.T) {
	r := newRun(&invoker{}, read("b0"), read("b1"))
	r.saved["both.b0"] = store.StepResult{Status: events.StatusDone}
	r.save("both.b1", events.StatusDone)
	if !said(t)(branchrun.Ended(r, "both.b0")) || !said(t)(branchrun.Ended(r, "both.b1")) {
		t.Error("a saved end was not found")
	}
	if _, kept := r.Result("both.b1"); !kept {
		t.Error("the end read from the store was not kept")
	}
	r.save("both.b2", store.StepRunning)
	if said(t)(branchrun.Ended(r, "both.b2")) || said(t)(branchrun.Ended(r, "both.none")) {
		t.Error("a step with no end is ended")
	}
}

func TestAWatchStopsOnceASiblingEndedTheGroupAndRaisesItsFence(t *testing.T) {
	if said(t)(branchrun.Stopped(context.Background())) || branchrun.WatchOf(context.Background()) != nil {
		t.Fatal("a context with no watch is stopped")
	}
	r := newRun(&invoker{}, read("b0"), read("b1"))
	g := groupOf(r)
	g.child = func(ctx context.Context, _ int) string {
		if said(t)(branchrun.Stopped(ctx)) {
			return "cut"
		}
		r.save("both.b1", events.StatusStopped)
		return outSplit
	}
	focused := &branchrun.Focus{Group: both, Index: 0}
	branchrun.Parallel[string](branchrun.Focused(context.Background(), focused), g)
	watched := g.contextOf(0)
	if !said(t)(branchrun.Stopped(watched)) || g.fence.RaisedBy() != "b1" {
		t.Errorf("the watch did not stop on the stopped sibling; fence raised by %q", g.fence.RaisedBy())
	}
}

func TestAWatchOverSiblingsStillRunningDoesNotStop(t *testing.T) {
	r := newRun(&invoker{}, read("b0"), read("b1"))
	g := groupOf(r)
	focused := &branchrun.Focus{Group: both, Index: 1}
	branchrun.Parallel[string](branchrun.Focused(context.Background(), focused), g)
	if said(t)(branchrun.Stopped(g.contextOf(1))) || g.fence.RaisedBy() != "" {
		t.Error("a watch over running siblings stopped")
	}
}

// said gives an answer whose read must not have failed.
func said(t *testing.T) func(bool, error) bool {
	t.Helper()
	return func(ended bool, err error) bool {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return ended
	}
}
