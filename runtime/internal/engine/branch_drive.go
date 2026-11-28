package engine

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/engine/fence"
	"github.com/baori-ai/baori/runtime/internal/engine/runlock"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// ErrBranchRefused marks a branch wake this guard does not run: a name that is not a branch wake's, a run this
// workspace's store does not hold, or a group and branch of that run that do not run in their own invocation. Lambda
// should not retry it.
var ErrBranchRefused = errors.New("the branch wake was refused")

// LeaseBranch is the lease scope a branch invocation holds while it drives its branch, keyed by its wake name, so a
// duplicate delivery of the wake does nothing while it is held.
const LeaseBranch = "branch"

// stoppedBySibling is the sentence of a branch stopped at a child boundary because a sibling ended its group.
const stoppedBySibling = "a sibling branch ended the parallel group, so this branch stopped at its next child step"

type focusKey struct{}

type watchKey struct{}

// focus is what a branch invocation drives: one branch of one group, and whether the drive reached it.
type focus struct {
	group   string
	index   int
	reached bool
	outcome flow
}

// watch reads, at each child boundary under a group whose branches run in their own invocations, whether a sibling
// ended the group: one whose saved end is stopped, or a failure no optional, fallback or continue carries. It raises
// the group's fence for it, so no write under the branch starts after.
type watch struct {
	r     *runner
	group string
	steps []plan.Step
	fence *fence.Fence
}

func focusOf(ctx context.Context) *focus {
	found, _ := ctx.Value(focusKey{}).(*focus)
	return found
}

func watchOf(ctx context.Context) *watch {
	found, _ := ctx.Value(watchKey{}).(*watch)
	return found
}

// watched gives a context whose child boundaries stop once a sibling of the group at a ended it.
func watched(ctx context.Context, r *runner, a at, f frame) context.Context {
	return context.WithValue(ctx, watchKey{}, &watch{r: r, group: a.path, steps: a.step.Steps, fence: f.fence})
}

func (w *watch) ended() bool {
	for i := range w.steps {
		s := &w.steps[i]
		res, err := w.r.e.options.Store.Step(w.r.run.ID, plan.Join(w.group, s.ID))
		carried := s.Optional || s.OrUse != nil || (s.Otherwise != nil && s.Otherwise.Action == plan.ActionContinue)
		if err == nil && (res.Status == events.StatusStopped || (hasFailed(res.Status) && !carried)) {
			w.fence.Raise(s.ID)
			return true
		}
	}
	return false
}

// driveFocus runs only the focused branch of the group at a, in its own invocation, and gives the group's away pause
// so nothing after the group runs here.
func (r *runner) driveFocus(ctx context.Context, a at, focused *focus) flow {
	f := r.parallelFrame(a)
	s := &a.step.Steps[focused.index]
	child := at{step: s, path: plan.Join(a.path, s.ID), key: s.ID, frame: f}
	focused.outcome = r.runStep(watched(ctx, r, a, f), child)
	focused.reached = true
	return awayPause()
}

// HandleBranch is the keyed handler of a branch wake (wakes.BranchPrefix): it runs one branch of a parallel group in
// this invocation. It refuses a wake naming a run or group this workspace does not run away. A branch with a saved
// end, or one another invocation holds the lease of, as a duplicate async delivery finds it, changes nothing. A branch
// that ends joins the group: the last to end arms the continue wake. A branch that split for time is started again.
func (e *Engine) HandleBranch(ctx context.Context, name string) error {
	r, a, index, err := e.branchOf(name)
	if err != nil || finalStatus(r.run.Status) {
		return err
	}
	path, key := plan.Join(a.path, a.step.Steps[index].ID), wakes.BranchKey{Run: r.run.ID, Group: a.path, Branch: index}
	if r.ended(path) || r.inParent(key) {
		return nil
	}
	driving, release, taken := r.takeBranch(ctx, name)
	if !taken {
		return nil
	}
	if r.ended(path) {
		release()
		return nil
	}
	r.armCheck(ctx, key)
	defer r.contexts.Drop(ctx, r.held())
	focused := &focus{group: a.path, index: index}
	r.driveTo(context.WithValue(driving, focusKey{}, focused), a.path)
	release()
	return r.branchDriven(ctx, a, focused)
}

// branchDriven is what a branch invocation does once its drive let the branch's lease go: a branch that ended joins
// the group, and one that split for time is started again in a new invocation.
func (r *runner) branchDriven(ctx context.Context, a at, focused *focus) error {
	if err := r.failed(); err != nil {
		return err
	}
	if r.ended(plan.Join(a.path, a.step.Steps[focused.index].ID)) {
		return r.joinBranch(a)
	}
	if focused.reached && focused.outcome.kind == flowPause && focused.outcome.status == store.RunRunning {
		return r.invokeBranch(ctx, wakes.BranchKey{Run: r.run.ID, Group: a.path, Branch: focused.index})
	}
	return nil
}

// branchOf loads the run a branch wake names and finds its group and branch, refusing what this workspace does not
// run away: a run its store does not hold, a group not entered, or a branch not in its own invocation.
func (e *Engine) branchOf(name string) (*runner, at, int, error) {
	keyed, ok := wakes.BranchOf(name)
	if !ok {
		return nil, at{}, 0, fmt.Errorf("%w: %q is not a branch wake's name", ErrBranchRefused, name)
	}
	r, err := e.load(keyed.Run)
	if errors.Is(err, store.ErrNotFound) {
		return nil, at{}, 0, fmt.Errorf("%w: run %s is not a run of this workspace", ErrBranchRefused, keyed.Run)
	}
	if err != nil {
		return nil, at{}, 0, err
	}
	a, found := r.awayGroup(keyed.Path)
	if !found || !r.awayable(a, keyed.Number) {
		return nil, at{}, 0, fmt.Errorf("%w: run %s has no branch %d of a group with key %s that runs in its own "+
			"invocation", ErrBranchRefused, keyed.Run, keyed.Number, keyed.Path)
	}
	return r, a, keyed.Number, nil
}

// awayGroup finds the entered parallel group whose path key is given and whose branches may run away.
func (r *runner) awayGroup(key string) (at, bool) {
	var found at
	plan.Walk(r.top, func(path string, s *plan.Step) {
		if s.Kind == plan.KindParallel && wakes.PathKey(path) == key && r.splitsAway(path) {
			found = at{step: s, path: path}
		}
	})
	saved, entered := r.result(found.path)
	return found, found.step != nil && entered && saved.Status == store.StepRunning
}

// driveTo replays the run's top-level steps from their saved results up to the one that holds the group, and runs
// that one, which reaches the focused branch alone.
func (r *runner) driveTo(ctx context.Context, group string) {
	head, _, _ := strings.Cut(group, ".")
	top := frame{scope: r.newScope(r.run.Input, r.top.UntrustedInput(r.run.Input)), parent: r.run.RootSpan}
	for i := range r.top.Steps {
		s := &r.top.Steps[i]
		outcome := r.runStep(ctx, at{step: s, path: s.ID, key: s.ID, frame: top})
		if s.ID == head || outcome.kind != flowNext {
			return
		}
	}
}

// takeBranch takes the branch's lease, renewed while it drives, and gives the drive's context, cancelled once the
// lease is lost, and what lets it go. False when another invocation holds it.
func (r *runner) takeBranch(ctx context.Context, name string) (context.Context, func(), bool) {
	holder := "branch_" + r.e.options.IDs.Hex(8)
	if !r.leaseBranch(name, holder) {
		return nil, nil, false
	}
	driving, lose := context.WithCancel(ctx)
	renewing, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for r.e.options.Clock.Sleep(renewing, runlock.Renew) == nil {
			if !r.leaseBranch(name, holder) {
				lose()
				return
			}
		}
	}()
	return driving, func() {
		stop()
		<-done
		lose()
		_, _ = r.e.options.Store.FreeLease(LeaseBranch, name, holder)
	}, true
}

func (r *runner) leaseBranch(name, holder string) bool {
	now := r.e.options.Clock.Now()
	lease := store.Lease{Scope: LeaseBranch, Key: name, Holder: holder, Until: now.Add(runlock.Term)}
	_, taken, err := r.e.options.Store.TakeLease(lease, now)
	return err == nil && taken
}
