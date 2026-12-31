// Package branchrun runs the branches of a parallel group in their own invocations, where the invocation seam is
// present: which branches may go, the once-only claims that arm each branch and join the group, the lease a branch
// invocation holds, the watch that stops a branch once a sibling ended its group, and the keyed handler of a branch
// wake. The engine gives it a run, and a group of that run, through narrow interfaces.
package branchrun

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/planpath"
	"github.com/baori-ai/baori/runtime/internal/engine/split"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// ErrRefused marks a branch wake this guard does not run: a name that is not a branch wake's, a run this workspace's
// store does not hold, or a group and branch of that run that do not run in their own invocation. Lambda should not
// retry it.
var ErrRefused = errors.New("the branch wake was refused")

// Lease is the lease scope a branch invocation holds while it drives its branch, keyed by its wake name, so a
// duplicate delivery of the wake does nothing while it is held.
const Lease = "branch"

// CheckAfter is when the keyed check of a branch in its own invocation fires: past three deliveries of at most
// Lambda's 15 minute ceiling each and its retry gaps of one and two minutes, so a branch whose every delivery crashed,
// or whose wake was never started, is driven again. The check is the branch wake itself, armed by name, so a branch
// with a saved end or a live lease ignores it.
const CheckAfter = time.Hour

// AwayMarker is the message of the pause a group gives while a branch runs in its own invocation.
const AwayMarker = "a parallel group waits for the branches that run in their own invocations"

// StoppedBySibling is the sentence of a branch stopped at a child boundary because a sibling ended its group.
const StoppedBySibling = "a sibling branch ended the parallel group, so this branch stopped at its next child step"

// The claims of a group whose branches run in their own invocations, under the store's once-only claim: each branch
// is armed once per run, group and branch, its wake is marked started, and the group joins once.
const (
	claimArmed   = "branch:armed"
	claimStarted = "branch:started"
	claimJoined  = "branch:joined"
)

// The holders of claimStarted: the invocation that started the wake, and a group entered again that found no such mark.
const (
	holderStarted = "started"
	holderAgain   = "again"
)

// claimInParent marks a branch whose wake could not be started, so it runs in the group's own invocation: its holder is
// holderParent. Any later read of it claims it as holderAway, which a branch already marked refuses.
const (
	claimInParent = "branch:parent"
	holderParent  = "parent"
	holderAway    = "away"
)

// Run is one loaded run as its branches reach it.
type Run interface {
	// Record is the run's record.
	Record() *store.Run
	// Top is the run's plan.
	Top() *plan.Plan
	// Result is the step result this drive holds at a path.
	Result(path string) (store.StepResult, bool)
	// Keep holds a step result read again from the store, as a branch in its own invocation saved it there.
	Keep(path string, res store.StepResult)
	// Arms is what arms, claims and starts the run's branches.
	Arms() Arms
}

// group is a parallel group of a run: its path and its step.
type group struct {
	path string
	step *plan.Step
}

// plainKind tells whether a step kind never pauses a run for a person or an outside answer, so a branch made of such
// steps alone can run in its own invocation. A write tool, a slow tool, an AI, research, approval, wait, waitFor or
// gate step anywhere under a branch keeps it in the group's own invocation.
func plainKind(kind string) bool {
	return slices.Contains([]string{
		plan.KindCode, plan.KindNotify, plan.KindMemory, plan.KindKnowledge, plan.KindSequence, plan.KindAgent,
		plan.KindEach, plan.KindReduce, plan.KindParallel,
	}, kind)
}

// Plain tells whether a step and everything under it may run in an invocation of its own.
func Plain(s *plan.Step) bool {
	plain := true
	plan.Walk(&plan.Plan{Steps: []plan.Step{*s}}, func(_ string, inside *plan.Step) {
		read := inside.Kind == plan.KindTool && inside.Access == "read" && !inside.Slow
		plain = plain && (read || plainKind(inside.Kind))
	})
	return plain
}

// SplitsAway tells whether the parallel group at path may send its branches away: the invocation seam is present,
// the group is in no loop item, and only sequences hold it, so a branch invocation reaches it from the run's record.
func SplitsAway(top *plan.Plan, path string, seam bool) bool {
	if !seam || strings.Contains(path, "/") {
		return false
	}
	for at := planpath.Parent(path); at != ""; at = planpath.Parent(at) {
		if s := planpath.StepAt(top, at); s == nil || s.Kind != plan.KindSequence {
			return false
		}
	}
	return true
}

// EndsGroup tells whether a branch's saved result ends its group: stopped, or a failure no optional, fallback or
// continue carries.
func EndsGroup(s *plan.Step, res store.StepResult) bool {
	carried := s.Optional || s.OrUse != nil || (s.Otherwise != nil && s.Otherwise.Action == plan.ActionContinue)
	failed := res.Status == events.StatusFailed || res.Status == store.StepRefused
	return res.Status == events.StatusStopped || (failed && !carried)
}

// awayable tells whether branch i of the group runs in its own invocation: within the cap and plain.
func awayable(r Run, g group, i int) bool {
	steps := g.step.Steps
	seam := SplitsAway(r.Top(), g.path, r.Arms().Invoker != nil)
	own := split.Own(split.Group{Branches: len(steps), Invocations: seam})
	return i < own && Plain(&steps[i])
}

// Ended tells whether a step has a saved end, reading the store again for one this drive has not seen end, as a
// branch in its own invocation saves it there. An end that cannot be read is an error and never read as none, as the
// branch may have ended.
func Ended(r Run, path string) (bool, error) {
	if res, ok := r.Result(path); ok && res.Status != store.StepRunning {
		return true, nil
	}
	res, err := r.Arms().Store.Step(r.Record().ID, path)
	if errors.Is(err, store.ErrNotFound) || (err == nil && res.Status == store.StepRunning) {
		return false, nil
	}
	if err != nil {
		return false, unreadEnd(path, err)
	}
	r.Keep(path, res)
	return true, nil
}

// awayEnded tells whether every branch of the group that runs in its own invocation has a saved end, with an error when
// one cannot be read.
func awayEnded(r Run, g group) (bool, error) {
	for i := range g.step.Steps {
		if !awayable(r, g, i) {
			continue
		}
		if ended, err := Ended(r, plan.Join(g.path, g.step.Steps[i].ID)); !ended {
			return false, err
		}
	}
	return true, nil
}

// awayGroup finds the entered parallel group whose path key is given and whose branches may run away.
func awayGroup(r Run, key string) (group, bool) {
	var found group
	seam := r.Arms().Invoker != nil
	plan.Walk(r.Top(), func(path string, s *plan.Step) {
		if s.Kind == plan.KindParallel && wakes.PathKey(path) == key && SplitsAway(r.Top(), path, seam) {
			found = group{path: path, step: s}
		}
	})
	saved, entered := r.Result(found.path)
	return found, found.step != nil && entered && saved.Status == store.StepRunning
}

// refusedName refuses a name that is not a branch wake's.
func refusedName(name string) error {
	return fmt.Errorf("%w: %q is not a branch wake's name", ErrRefused, name)
}

// refusedRun refuses a run this workspace's store does not hold.
func refusedRun(runID string) error {
	return fmt.Errorf("%w: run %s is not a run of this workspace", ErrRefused, runID)
}

// refusedBranch refuses a group or branch of the run that does not run in its own invocation.
func refusedBranch(keyed wakes.Keyed) error {
	return fmt.Errorf("%w: run %s has no branch %d of a group with key %s that runs in its own invocation",
		ErrRefused, keyed.Run, keyed.Number, keyed.Path)
}
