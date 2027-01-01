package branchrun_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/branchrun"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
)

func TestWithNoSeamEveryBranchRunsHereAndTheGroupJoinsTheirOutcomes(t *testing.T) {
	r := newRun(nil, read("b0"), read("b1"))
	g := groupOf(r)
	g.child = func(_ context.Context, i int) string { return []string{"a", "b"}[i] }
	if got := branchrun.Parallel[string](context.Background(), g); got != "a,b" {
		t.Errorf("the group gave %q, want a,b", got)
	}
}

func TestABranchThatFailsRaisesTheFenceAndCancelsItsSiblingsButNotAGateHolder(t *testing.T) {
	r := newRun(nil, read("b0"), plan.Step{ID: "g", Kind: plan.KindGate})
	g := groupOf(r)
	g.child = func(_ context.Context, i int) string { return []string{"fail", "held"}[i] }
	if got := branchrun.Parallel[string](context.Background(), g); got != "fail,held" || g.fence.RaisedBy() != "b0" {
		t.Errorf("the group gave %q with the fence raised by %q", got, g.fence.RaisedBy())
	}
	if g.contextOf(0).Err() == nil || g.contextOf(1).Err() != nil {
		t.Error("the gate holder ran in the group's context, or the failed branch did not")
	}
}

func TestWithTheSeamEachPlainBranchGoesAwayAndTheGroupPauses(t *testing.T) {
	seam := &invoker{}
	r := newRun(seam, read("b0"), read("b1"))
	g := groupOf(r)
	if got := branchrun.Parallel[string](context.Background(), g); got != outAway {
		t.Errorf("the group gave %q, want away", got)
	}
	if seam.count() != 2 || g.contextOf(0) != nil || g.contextOf(1) != nil {
		t.Errorf("started %d wakes and ran children here", seam.count())
	}
	checks := r.arms.Wakes.(*wakestest.Recorder).Of(wakestest.VerbOnce)
	if len(checks) != 2 || !checks[0].Wake.At.Equal(standing{}.Now().Add(branchrun.CheckAfter)) {
		t.Errorf("armed checks %+v", checks)
	}
}

func TestAGroupWhoseAwayBranchEndedMeanwhileSettlesItAndJoins(t *testing.T) {
	r := newRun(&invoker{}, read("b0"), plan.Step{ID: "w", Kind: plan.KindTool, Access: "write"})
	g := groupOf(r)
	g.child = func(_ context.Context, i int) string {
		if i == 1 {
			r.save("both.b0", events.StatusDone)
		}
		return []string{"from-store", "here"}[i]
	}
	if got := branchrun.Parallel[string](context.Background(), g); got != "from-store,here" {
		t.Errorf("the group gave %q", got)
	}
}

// sentAway sends the branches of a group away and gives which went.
func sentAway(t *testing.T, g *fakeGroup) []bool {
	t.Helper()
	away, err := branchrun.SendAway(context.Background(), g)
	if err != nil {
		t.Fatal(err)
	}
	return away
}

// unread is a store that cannot read the saved end of a step once so many reads were answered.
type unread struct {
	branchrun.Store
	answered int
}

func (s *unread) Step(runID, path string) (store.StepResult, error) {
	if s.answered--; s.answered < 0 {
		return store.StepResult{}, errFailing
	}
	return s.Store.Step(runID, path)
}

// A group that cannot read whether its branches ended runs none of them here and waits to read them again: as it is
// entered, and as its own branches ended.
//
// @obligation AC-31
func TestAC31AGroupThatCannotReadTheEndsOfItsBranchesWaits(t *testing.T) {
	for name, answered := range map[string]int{"as it is entered": 0, "as its own branches ended": 2} {
		seam := &invoker{}
		r := newRun(seam, read("b0"), read("b1"))
		r.arms.Store = &unread{Store: r.arms.Store, answered: answered}
		g := groupOf(r)
		got := branchrun.Parallel[string](context.Background(), g)
		if got != outUnread || seam.count() != answered || g.contextOf(0) != nil {
			t.Errorf("%s the group gave %q and started %d branches", name, got, seam.count())
		}
	}
}

func TestAGroupEnteredAgainSendsNoBranchWithASavedEnd(t *testing.T) {
	seam := &invoker{}
	r := newRun(seam, read("b0"), read("b1"))
	r.save("both.b0", events.StatusDone)
	away := sentAway(t, groupOf(r))
	if away[0] || !away[1] || seam.count() != 1 {
		t.Errorf("away %v with %d wakes started", away, seam.count())
	}
}

func TestABranchWhoseWakeCannotStartIsKeptHereAndItsCheckCancelled(t *testing.T) {
	r := newRun(&invoker{refuse: true}, read("b0"), read("b1"))
	if away := sentAway(t, groupOf(r)); away[0] {
		t.Error("a branch whose wake failed is away")
	}
	if got := r.arms.Wakes.(*wakestest.Recorder).Of(wakestest.VerbCancel); len(got) != 2 {
		t.Errorf("cancelled %d checks, want one for each branch", len(got))
	}
	if again := sentAway(t, groupOf(r)); again[0] {
		t.Error("a branch kept here went away when the group was entered again")
	}
}

func TestABranchWhoseCheckReadItFirstStaysAway(t *testing.T) {
	r := newRun(&invoker{refuse: true}, read("b0"), read("b1"))
	if _, err := r.arms.Store.ClaimUnique("branch:parent", []string{runA, both, "0"}, outAway); err != nil {
		t.Fatal(err)
	}
	if away := sentAway(t, groupOf(r)); !away[0] {
		t.Error("a branch its check drives was kept here")
	}
	if !strings.Contains(r.logs.String(), "stays away") {
		t.Errorf("the branch kept away was not logged: %s", r.logs.String())
	}
}

// failingStore fails every claim.
type failingStore struct{ branchrun.Store }

func (failingStore) ClaimUnique(string, []string, string) (bool, error) {
	return false, errFailing
}

func TestAGroupWaitsWhileAClaimOfItsBranchesCannotBeRead(t *testing.T) {
	r := newRun(&invoker{}, read("b0"), read("b1"))
	r.arms.Store = failingStore{r.arms.Store}
	g := groupOf(r)
	if got := branchrun.Parallel[string](context.Background(), g); got != outUnread || g.contextOf(0) != nil {
		t.Errorf("the group gave %q and ran its branch here: %v", got, g.contextOf(0) != nil)
	}
}

// deafStore fails each claim of the names it holds.
type deafStore struct {
	branchrun.Store
	names []string
}

func (s deafStore) ClaimUnique(tool string, key []string, holder string) (bool, error) {
	if slices.Contains(s.names, tool) {
		return false, errFailing
	}
	return s.Store.ClaimUnique(tool, key, holder)
}

// A group entered again never says who runs a branch from a claim it could not read.
//
// @obligation AC-31
func TestAC31AGroupEnteredAgainWaitsWhileItCannotReadWhoRunsABranch(t *testing.T) {
	for _, claim := range []string{"branch:armed", "branch:parent", "branch:started"} {
		seam := &invoker{}
		r := newRun(seam, read("b0"), read("b1"))
		sentAway(t, groupOf(r))
		r.arms.Store = deafStore{r.arms.Store, []string{claim}}
		g := groupOf(r)
		if got := branchrun.Parallel[string](context.Background(), g); got != outUnread || g.contextOf(0) != nil {
			t.Errorf("with %s unread the group gave %q and ran its branch: %v", claim, got, g.contextOf(0) != nil)
		}
		if seam.count() != 2 {
			t.Errorf("with %s unread %d wakes were started, want the first two", claim, seam.count())
		}
	}
}

// A guard that dies between claiming a branch and starting its wake leaves a branch nobody runs: the group entered
// again starts it. Until that branch ends each later entry does so again, which its lease and its saved end make
// harmless; a branch whose start was marked is never started again.
//
// @obligation AC-31
func TestAC31ABranchClaimedAndNeverStartedIsStartedByTheGroupThatComesBack(t *testing.T) {
	seam := &invoker{}
	r := newRun(seam, read("b0"), read("b1"))
	if _, err := r.arms.Store.ClaimUnique("branch:armed", []string{runA, both, "0"}, "arm_dead"); err != nil {
		t.Fatal(err)
	}
	if away := sentAway(t, groupOf(r)); !away[0] || seam.count() != 2 {
		t.Errorf("away %v with %d wakes started", away, seam.count())
	}
	if away := sentAway(t, groupOf(r)); !away[0] || !away[1] || seam.count() != 3 {
		t.Errorf("away %v with %d wakes in all, want only the late one started again", away, seam.count())
	}
}

func TestABranchCheckThatCannotBeArmedIsLoggedAndWithNoSchedulerNothingIsArmed(t *testing.T) {
	r := newRun(&invoker{}, read("b0"), read("b1"))
	r.arms.Wakes.(*wakestest.Recorder).FailWith(func(wakestest.Call) error { return errFailing })
	sentAway(t, groupOf(r))
	if !strings.Contains(r.logs.String(), "could not be armed") {
		t.Errorf("the failed check was not logged: %s", r.logs.String())
	}
	bare := newRun(&invoker{}, read("b0"), read("b1"))
	bare.arms.Wakes = nil
	if away := sentAway(t, groupOf(bare)); !away[0] {
		t.Error("a branch with no scheduler did not go away")
	}
}

func TestARunIDThatCannotNameAWakeKeepsItsBranchesHere(t *testing.T) {
	r := newRun(&invoker{}, read("b0"), read("b1"))
	r.run.ID = "not a run id!"
	if away := sentAway(t, groupOf(r)); away[0] {
		t.Error("a branch whose wake has no name is away")
	}
}

func TestAFocusedBranchSaysWhetherItSplitForTime(t *testing.T) {
	r := newRun(&invoker{}, read("b0"), read("b1"))
	g := groupOf(r)
	g.child = func(context.Context, int) string { return outSplit }
	focused := &branchrun.Focus{Group: both, Index: 1}
	got := branchrun.Parallel[string](branchrun.Focused(context.Background(), focused), g)
	if got != outAway || !focused.Reached || !focused.Again || g.contextOf(0) != nil {
		t.Errorf("the focused drive gave %q and %+v", got, focused)
	}
	if branchrun.FocusOf(context.Background()) != nil {
		t.Error("a context with no focus has one")
	}
}
