package engine

import (
	"context"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/listening"
	"github.com/baori-ai/baori/runtime/internal/engine/planpath"
	"github.com/baori-ai/baori/runtime/internal/engine/split"
	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// The claims of a group whose branches run in their own invocations, under the store's once-only claim: each branch
// is armed once per run, group and branch, and the group joins once.
const (
	claimArmed  = "branch:armed"
	claimJoined = "branch:joined"
)

// claimInParent marks a branch whose wake could not be started, so it runs in the group's own invocation: its holder is
// holderParent. Any later read of it claims it as holderAway, which a branch already marked refuses.
const (
	claimInParent = "branch:parent"
	holderParent  = "parent"
	holderAway    = "away"
)

// BranchCheckAfter is when the keyed check of a branch in its own invocation fires: past three deliveries of at most
// Lambda's 15 minute ceiling each and its retry gaps of one and two minutes, so a branch whose every delivery crashed,
// or whose wake was never started, is driven again. The check is the branch wake itself, armed by name, so a branch
// with a saved end or a live lease ignores it.
const BranchCheckAfter = time.Hour

// awayMarker is the message of the pause a group gives while a branch runs in its own invocation.
const awayMarker = "a parallel group waits for the branches that run in their own invocations"

// plainKind tells whether a step kind never pauses a run for a person or an outside answer, so a branch made of such
// steps alone can run in its own invocation. A write tool, a slow tool, an AI, research, approval, wait, waitFor or
// gate step anywhere under a branch keeps it in the group's own invocation.
func plainKind(kind string) bool {
	return slices.Contains([]string{
		plan.KindCode, plan.KindNotify, plan.KindMemory, plan.KindKnowledge, plan.KindSequence, plan.KindAgent,
		plan.KindEach, plan.KindReduce, plan.KindParallel,
	}, kind)
}

// away is what a group that sent branches away holds once its own branches ended: which branches are away, the frame
// its children run in and what each branch run here gave.
type away struct {
	away     []bool
	frame    frame
	outcomes []flow
}

// awayPause is the pause a group gives while a branch is away: the run stays running and its lease is let go as the
// drive ends.
func awayPause() flow {
	return flow{kind: flowPause, status: store.RunRunning, message: awayMarker}
}

// plainStep tells whether a step and everything under it may run in an invocation of its own.
func plainStep(s *plan.Step) bool {
	plain := true
	plan.Walk(&plan.Plan{Steps: []plan.Step{*s}}, func(_ string, inside *plan.Step) {
		read := inside.Kind == plan.KindTool && inside.Access == "read" && !inside.Slow
		plain = plain && (read || plainKind(inside.Kind))
	})
	return plain
}

// splitsAway tells whether the parallel group at path may send its branches away: the invocation seam is present,
// the group is in no loop item, and only sequences hold it, so a branch invocation reaches it from the run's record.
func (r *runner) splitsAway(path string) bool {
	if r.e.options.BranchWakes == nil || strings.Contains(path, "/") {
		return false
	}
	for at := planpath.Parent(path); at != ""; at = planpath.Parent(at) {
		if s := planpath.StepAt(r.top, at); s == nil || s.Kind != plan.KindSequence {
			return false
		}
	}
	return true
}

// awayable tells whether branch i of the group at a runs in its own invocation: within the cap and plain.
func (r *runner) awayable(a at, i int) bool {
	steps := a.step.Steps
	own := split.Own(split.Group{Branches: len(steps), Invocations: r.splitsAway(a.path)})
	return i < own && plainStep(&steps[i])
}

// runParallel runs its children at once. A child's optional failure is settled inside runStep, so any failure that
// comes back is a required one: it cancels the siblings still running and fails the group. A child holding a gate is
// not cancelled, so the gate's answer decides whatever order the children finish in; it still stops on the run's own
// cancel and on its worker deadline. No write in the group starts once a sibling has ended it. Where the invocation
// seam is present a branch may run in its own invocation instead (sendAway); a branch invocation drives only its own.
func (r *runner) runParallel(ctx context.Context, a at) flow {
	if focused := focusOf(ctx); focused != nil && focused.group == a.path {
		return r.driveFocus(ctx, a, focused)
	}
	steps := a.step.Steps
	f := r.parallelFrame(a)
	sent := away{away: r.sendAway(ctx, a), frame: f, outcomes: make([]flow, len(steps))}
	sentAway := slices.Contains(sent.away, true)
	watching := ctx
	if sentAway {
		watching = watched(ctx, r, a, f)
	}
	group, cancel := context.WithCancel(watching)
	defer cancel()
	work := listening.NewSiblings(len(steps))
	var children sync.WaitGroup
	for i := range steps {
		if sent.away[i] {
			work.Done()
			continue
		}
		children.Go(func() {
			child := at{step: &steps[i], path: plan.Join(a.path, steps[i].ID), key: steps[i].ID, frame: f}
			sent.outcomes[i] = r.runBranch(branchRun{own: ctx, group: group, cancel: cancel, work: work}, child)
		})
	}
	children.Wait()
	if sentAway {
		return r.joinAway(ctx, a, sent)
	}
	return r.boundary(ctx, a).Ended(merged(sent.outcomes))
}

// branchRun is where one branch of a group runs in the group's own invocation: the group's context, which a sibling's
// ending cancels, the context a gate holder runs in instead, the cancel, and the siblings still at work.
type branchRun struct {
	own    context.Context
	group  context.Context
	cancel context.CancelFunc
	work   *listening.Siblings
}

// runBranch runs one branch in the group's own invocation; a branch that fails or stops raises the group's fence and
// cancels the siblings that do not hold a gate.
func (r *runner) runBranch(in branchRun, child at) flow {
	ctx := in.group
	if stepplan.HoldsGateOrFallback(child.step) {
		ctx = in.own
	}
	outcome := r.untilSiblingsEnd(ctx, child, r.runStep(ctx, child), in.work)
	if outcome.kind == flowFail || outcome.kind == flowStop {
		child.frame.fence.Raise(child.step.ID)
		in.cancel()
	}
	return outcome
}

// sendAway arms a branch wake for each awayable branch without a saved end, once per run, group and branch, and says
// which branches are away. A branch whose wake could not be armed runs here.
func (r *runner) sendAway(ctx context.Context, a at) []bool {
	steps := a.step.Steps
	away := make([]bool, len(steps))
	if !r.splitsAway(a.path) {
		return away
	}
	holder := "arm_" + r.e.options.IDs.Hex(8)
	for i := range steps {
		if r.awayable(a, i) && !r.ended(plan.Join(a.path, steps[i].ID)) {
			away[i] = r.armBranch(ctx, wakes.BranchKey{Run: r.run.ID, Group: a.path, Branch: i}, holder)
		}
	}
	return away
}

// armBranch claims a branch's arming once, arms its keyed check and starts its wake; a branch armed before is away
// unless it was kept in the group's own invocation, as one whose wake could not be started is.
func (r *runner) armBranch(ctx context.Context, key wakes.BranchKey, holder string) bool {
	first, err := r.e.options.Store.ClaimUnique(claimArmed, claimKey(key), holder)
	if err != nil {
		r.warnBranch(key, "a branch could not be claimed, so it runs in this invocation", err)
		return false
	}
	if !first {
		return !r.inParent(key)
	}
	r.armCheck(ctx, key)
	return r.invokeBranch(ctx, key) == nil || !r.keepInParent(ctx, key)
}

// claimKey is the key of a branch's claims: its run, group and place.
func claimKey(key wakes.BranchKey) []string {
	return []string{key.Run, key.Group, strconv.Itoa(key.Branch)}
}

// keepInParent marks a branch whose wake could not be started as one the group's own invocation runs, so a group
// entered again, after a split for time, drives it there and no other invocation does, and cancels its check. False
// when the mark was not made: the store failed, or the branch's check read it first and drives it, so it stays away.
func (r *runner) keepInParent(ctx context.Context, key wakes.BranchKey) bool {
	kept, err := r.e.options.Store.ClaimUnique(claimInParent, claimKey(key), holderParent)
	if err != nil || !kept {
		r.warnBranch(key, "a branch whose wake did not start stays away, where its check drives it", err)
		return false
	}
	if wake, err := wakes.ForBranch(key, r.e.options.Clock.Now()); err == nil && r.e.options.Wakes != nil {
		_ = r.e.options.Wakes.Cancel(ctx, wake)
	}
	return true
}

// inParent tells whether a branch was marked as one the group's own invocation runs. A store that cannot answer
// leaves it away, where its keyed check drives it.
func (r *runner) inParent(key wakes.BranchKey) bool {
	away, err := r.e.options.Store.ClaimUnique(claimInParent, claimKey(key), holderAway)
	return err == nil && !away
}

// armCheck arms the branch's keyed check BranchCheckAfter from now through the wake scheduler, by the branch wake's own
// name, so arming it again moves it and never adds a second. Without a scheduler nothing is armed.
func (r *runner) armCheck(ctx context.Context, key wakes.BranchKey) {
	if r.e.options.Wakes == nil {
		return
	}
	wake, err := wakes.ForBranch(key, r.e.options.Clock.Now().Add(BranchCheckAfter))
	if err == nil {
		err = r.e.options.Wakes.Once(ctx, wake)
	}
	if err != nil {
		r.warnBranch(key, "a branch's check could not be armed", err)
	}
}

// invokeBranch starts one branch's wake through the invocation seam.
func (r *runner) invokeBranch(ctx context.Context, key wakes.BranchKey) error {
	wake, err := wakes.ForBranch(key, r.e.options.Clock.Now())
	if err == nil {
		err = r.e.options.BranchWakes.Invoke(ctx, wake)
	}
	if err != nil {
		r.warnBranch(key, "a branch wake could not be started, so the branch runs in this invocation", err)
	}
	return err
}

func (r *runner) warnBranch(key wakes.BranchKey, message string, err error) {
	r.e.options.Logger.Warn(message, slog.String("runId", key.Run), slog.String("group", key.Group),
		slog.Int("branch", key.Branch), slog.Any("error", err))
}

// ended tells whether a step has a saved end, reading the store again for one this drive has not seen end, as a
// branch in its own invocation saves it there.
func (r *runner) ended(path string) bool {
	if res, ok := r.result(path); ok && res.Status != store.StepRunning {
		return true
	}
	res, err := r.e.options.Store.Step(r.run.ID, path)
	if err != nil || res.Status == store.StepRunning {
		return false
	}
	r.mu.Lock()
	r.saved[path] = res
	r.count(path, res)
	r.mu.Unlock()
	return true
}

// awayEnded tells whether every branch of the group at a that runs in its own invocation has a saved end.
func (r *runner) awayEnded(a at) bool {
	for i := range a.step.Steps {
		if r.awayable(a, i) && !r.ended(plan.Join(a.path, a.step.Steps[i].ID)) {
			return false
		}
	}
	return true
}

// joinAway is where a group with a branch away goes once its own branches ended: with every away branch ended it
// settles them from their saved ends and ends as any group does; else it pauses, and the last branch to end arms the
// continue wake.
func (r *runner) joinAway(ctx context.Context, a at, sent away) flow {
	if !r.awayEnded(a) {
		return awayPause()
	}
	settled := slices.Clone(sent.outcomes)
	for i := range a.step.Steps {
		if sent.away[i] {
			s := &a.step.Steps[i]
			settled[i] = r.runStep(ctx, at{step: s, path: plan.Join(a.path, s.ID), key: s.ID, frame: sent.frame})
		}
	}
	return r.boundary(ctx, a).Ended(merged(settled))
}

// joinBranch runs, under the run's lock, once a branch in its own invocation ended: when the group has not ended and
// every away branch has a saved end, the one claim of the group that wins arms exactly one continue wake.
func (r *runner) joinBranch(a at) error {
	defer r.e.runs.Lock(r.run.ID)()
	group, err := r.e.options.Store.Step(r.run.ID, a.path)
	if err != nil {
		return err
	}
	if group.Status != store.StepRunning || !r.awayEnded(a) {
		return nil
	}
	won, err := r.e.options.Store.ClaimUnique(claimJoined, []string{r.run.ID, a.path}, "join_"+r.e.options.IDs.Hex(8))
	if err != nil || !won {
		return err
	}
	r.continueNext()
	return nil
}
