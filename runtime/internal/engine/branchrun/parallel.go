package branchrun

import (
	"context"
	"slices"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/engine/fence"
	"github.com/baori-ai/baori/runtime/internal/engine/listening"
	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// Entered is a parallel group of a run as a drive enters it.
type Entered interface {
	Run
	// At is the group's path and its step.
	At() (string, *plan.Step)
}

// Group is a parallel group a drive runs, with the frame its children run in. F is what a step gives the drive.
type Group[F any] interface {
	Entered
	// Fence is the fence of the frame the group's children run in.
	Fence() *fence.Fence
	// Child runs the group's child i in the group's frame.
	Child(ctx context.Context, i int) F
	// Settle waits, for a child paused on a person, until its siblings end, as any group's child does.
	Settle(ctx context.Context, i int, outcome F, work *listening.Siblings) F
	// Ends tells whether a child's outcome failed or stopped, which ends the group.
	Ends(outcome F) bool
	// SplitForTime tells whether a child's outcome paused the run to go on in the next invocation.
	SplitForTime(outcome F) bool
	// Joined ends the group from what its children gave, at the group's boundary.
	Joined(ctx context.Context, outcomes []F) F
	// Away is the pause the group gives while a branch runs in its own invocation; the run stays running.
	Away() F
	// Unread is the pause the group gives when the end or the claim of a branch cannot be read; the run is woken to read
	// it again.
	Unread(ctx context.Context, err error) F
}

// branchIn is where one branch of a group runs in the group's own invocation: the group's context, which a sibling's
// ending cancels, the context a gate holder runs in instead, the cancel, and the siblings still at work.
type branchIn[F any] struct {
	h      Group[F]
	own    context.Context
	group  context.Context
	cancel context.CancelFunc
	work   *listening.Siblings
}

// Parallel runs a group's children at once. A child's optional failure is settled inside the child, so any failure
// that comes back is a required one: it cancels the siblings still running and fails the group. A child holding a gate
// is not cancelled, so the gate's answer decides whatever order the children finish in; it still stops on the run's
// own cancel and on its worker deadline. No write in the group starts once a sibling has ended it. Where the
// invocation seam is present a branch may run in its own invocation instead (SendAway); a branch invocation drives
// only its own.
func Parallel[F any](ctx context.Context, h Group[F]) F {
	path, step := h.At()
	if focused := FocusOf(ctx); focused != nil && focused.Group == path {
		return driveFocus(ctx, h, focused)
	}
	steps := step.Steps
	away, err := SendAway(ctx, h)
	if err != nil {
		return h.Unread(ctx, err)
	}
	outcomes := make([]F, len(steps))
	sentAway := slices.Contains(away, true)
	watching := ctx
	if sentAway {
		watching = watched(ctx, h, h.Fence())
	}
	inGroup, cancel := context.WithCancel(watching)
	defer cancel()
	in := branchIn[F]{h: h, own: ctx, group: inGroup, cancel: cancel, work: listening.NewSiblings(len(steps))}
	var children sync.WaitGroup
	for i := range steps {
		if away[i] {
			in.work.Done()
			continue
		}
		children.Go(func() { outcomes[i] = in.run(i) })
	}
	children.Wait()
	if sentAway {
		return joinAway(ctx, h, away, outcomes)
	}
	return h.Joined(ctx, outcomes)
}

// driveFocus runs only the focused branch of the group, in its own invocation, and gives the group's away pause so
// nothing after the group runs here.
func driveFocus[F any](ctx context.Context, h Group[F], focused *Focus) F {
	outcome := h.Child(watched(ctx, h, h.Fence()), focused.Index)
	focused.Reached, focused.Again = true, h.SplitForTime(outcome)
	return h.Away()
}

// run runs one branch in the group's own invocation; a branch that fails or stops raises the group's fence and
// cancels the siblings that do not hold a gate.
func (in branchIn[F]) run(i int) F {
	_, step := in.h.At()
	s := &step.Steps[i]
	ctx := in.group
	if stepplan.HoldsGateOrFallback(s) {
		ctx = in.own
	}
	outcome := in.h.Settle(ctx, i, in.h.Child(ctx, i), in.work)
	if in.h.Ends(outcome) {
		in.h.Fence().Raise(s.ID)
		in.cancel()
	}
	return outcome
}

// SendAway arms a branch wake for each awayable branch without a saved end, once per run, group and branch, and says
// which branches are away. A branch whose wake could not be started runs here. One whose end or claim cannot be read
// may have ended or be away, so that is an error and no branch runs here.
func SendAway(ctx context.Context, h Entered) ([]bool, error) {
	g := groupOf(h)
	away := make([]bool, len(g.step.Steps))
	arms := h.Arms()
	if !SplitsAway(h.Top(), g.path, arms.Invoker != nil) {
		return away, nil
	}
	holder := "arm_" + arms.IDs.Hex(8)
	for i := range g.step.Steps {
		if !awayable(h, g, i) {
			continue
		}
		ended, err := Ended(h, plan.Join(g.path, g.step.Steps[i].ID))
		if err != nil {
			return nil, err
		}
		if ended {
			continue
		}
		away[i], err = arms.arm(ctx, wakes.BranchKey{Run: h.Record().ID, Group: g.path, Branch: i}, holder)
		if err != nil {
			return nil, err
		}
	}
	return away, nil
}

// groupOf is the group a drive entered.
func groupOf(h Entered) group {
	path, step := h.At()
	return group{path: path, step: step}
}

// joinAway is where a group with a branch away goes once its own branches ended: with every away branch ended it
// settles them from their saved ends and ends as any group does; else it pauses, and the last branch to end arms the
// continue wake.
func joinAway[F any](ctx context.Context, h Group[F], away []bool, outcomes []F) F {
	ended, err := awayEnded(h, groupOf(h))
	if err != nil {
		return h.Unread(ctx, err)
	}
	if !ended {
		return h.Away()
	}
	settled := slices.Clone(outcomes)
	for i := range away {
		if away[i] {
			settled[i] = h.Child(ctx, i)
		}
	}
	return h.Joined(ctx, settled)
}
