package branchrun

import (
	"context"
	"errors"

	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// Driven is a loaded run a branch invocation drives.
type Driven interface {
	Run
	// Drive replays the run's top-level steps up to the one that holds the group, and runs that one.
	Drive(ctx context.Context, group string)
	// Drop lets go of what the worker holds of this drive's loop contexts.
	Drop(ctx context.Context)
	// Failed is the store failure the drive met, nil for none.
	Failed() error
	// Lock takes the run's lock and gives back the release.
	Lock() func()
	// Next arms the wake that continues the run in its next invocation.
	Next()
}

// Handle is the keyed handler of a branch wake (wakes.BranchPrefix): it runs one branch of a parallel group in this
// invocation, open loading the run the wake names. It refuses a wake naming a run or group this workspace does not run
// away. A branch with a saved end, or one another invocation holds the lease of, as a duplicate async delivery finds
// it, changes nothing. A branch that ends joins the group: the last to end arms the continue wake. A branch that split
// for time is started again. One whose end, place or lease cannot be read is not driven: its check wakes it again.
func Handle[R Driven](ctx context.Context, name string, open func(runID string) (R, error)) error {
	r, g, index, err := branchOf(name, open)
	if err != nil || stepplan.Final(r.Record().Status) {
		return err
	}
	path := plan.Join(g.path, g.step.Steps[index].ID)
	key := wakes.BranchKey{Run: r.Record().ID, Group: g.path, Branch: index}
	arms := r.Arms()
	if ended, err := Ended(r, path); ended || err != nil {
		return arms.later(ctx, key, err)
	}
	if kept, err := arms.inParent(key); kept || err != nil {
		return arms.later(ctx, key, err)
	}
	driving, release, taken, err := arms.take(ctx, name)
	if !taken {
		return arms.later(ctx, key, err)
	}
	if ended, err := Ended(r, path); ended || err != nil {
		release()
		return arms.later(ctx, key, err)
	}
	arms.check(ctx, key)
	defer r.Drop(ctx)
	focused := &Focus{Group: g.path, Index: index}
	r.Drive(Focused(driving, focused), g.path)
	release()
	return driven(ctx, r, g, focused)
}

// driven is what a branch invocation does once its drive let the branch's lease go: a branch that ended joins the
// group, and one that split for time is started again in a new invocation.
func driven(ctx context.Context, r Driven, g group, focused *Focus) error {
	if err := r.Failed(); err != nil {
		return err
	}
	ended, err := Ended(r, plan.Join(g.path, g.step.Steps[focused.Index].ID))
	if err != nil {
		return err
	}
	if ended {
		return join(r, g)
	}
	if focused.Reached && focused.Again {
		return r.Arms().invoke(ctx, wakes.BranchKey{Run: r.Record().ID, Group: g.path, Branch: focused.Index})
	}
	return nil
}

// branchOf loads the run a branch wake names and finds its group and branch, refusing what this workspace does not
// run away: a run its store does not hold, a group not entered, or a branch not in its own invocation.
func branchOf[R Driven](name string, open func(runID string) (R, error)) (R, group, int, error) {
	var none R
	keyed, ok := wakes.BranchOf(name)
	if !ok {
		return none, group{}, 0, refusedName(name)
	}
	r, err := open(keyed.Run)
	if errors.Is(err, store.ErrNotFound) {
		return none, group{}, 0, refusedRun(keyed.Run)
	}
	if err != nil {
		return none, group{}, 0, err
	}
	g, found := awayGroup(r, keyed.Path)
	if !found || !awayable(r, g, keyed.Number) {
		return none, group{}, 0, refusedBranch(keyed)
	}
	return r, g, keyed.Number, nil
}

// join runs, under the run's lock, once a branch in its own invocation ended: when the group has not ended and every
// away branch has a saved end, the one claim of the group that wins arms exactly one continue wake. When an end
// or the claim cannot be read this may be the last branch, so the run is woken all the same and its group reads again.
func join(r Driven, g group) error {
	defer r.Lock()()
	arms := r.Arms()
	saved, err := arms.Store.Step(r.Record().ID, g.path)
	ended := false
	if err == nil && saved.Status == store.StepRunning {
		ended, err = awayEnded(r, g)
	}
	if err != nil {
		r.Next()
	}
	if !ended {
		return err
	}
	won, err := arms.Store.ClaimUnique(claimJoined, []string{r.Record().ID, g.path}, "join_"+arms.IDs.Hex(8))
	if won || err != nil {
		r.Next()
	}
	return err
}
