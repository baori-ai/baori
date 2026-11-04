package engine

import (
	"context"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// keyFailedSteps holds, in the shows of an approval.requested event, the failed steps behind a false the guard did not
// trust. It sits only in the event, never in what the person approves, and the dot keeps it apart from a field of an
// author's show.
const keyFailedSteps = "baori.failedSteps"

// neverRan is what a step that has no error of its own says for itself: the group around it failed first.
const neverRan = "it did not run"

// failedStep is a step whose answer a condition cannot read.
type failedStep struct {
	key     string
	path    string
	message string
}

// recordFailedInside notes the steps under a finished group or sub-agent that have no answer: under the group's key and
// under each one's own key. A step's own key is noted only where nothing holds a value, so a key another step answered
// stays read as answered. It works from the saved results, so a resume finds the same steps, including inside a failed
// group, whose children are not replayed.
func (r *runner) recordFailedInside(a at) {
	inside := r.failedUnder(a.step, a.path)
	if len(inside) == 0 {
		return
	}
	a.frame.scope.recordFailed(a.key, inside...)
	for _, found := range inside {
		a.frame.scope.recordFailedIfEmpty(found)
	}
}

func (r *runner) failedUnder(s *plan.Step, path string) []failedStep {
	children := s.Steps
	if s.Plan != nil {
		children = s.Plan.Steps
	}
	found := []failedStep{}
	for i := range children {
		found = append(found, r.failedAt(children[i].ID, &children[i], plan.Join(path, children[i].ID))...)
	}
	return found
}

// failedAt lists what has no answer at a step and under it. A skipped step has nothing under it to answer, and a step
// whose fallback ran is answered for by the fallback, which runs under the same key.
func (r *runner) failedAt(key string, s *plan.Step, path string) []failedStep {
	res, ran := r.result(path)
	if ran && res.Status == events.StatusSkipped {
		return nil
	}
	found := r.failedUnder(s, path)
	if s.OrUse != nil {
		fallback := plan.Join(path, s.OrUse.ID)
		if _, used := r.result(fallback); used {
			return append(found, r.failedAt(key, s.OrUse, fallback)...)
		}
	}
	if !ran {
		return append(found, failedStep{key: key, path: path, message: neverRan})
	}
	if res.Status != events.StatusDone {
		return append(found, failedStep{key: key, path: path, message: res.Error})
	}
	return found
}

// askOrSkip reads an approval's condition: whether the approval goes to its approvers, and the failed steps to show
// them when only a false stands in the way (FR-52). A false that reads a failed step is not trusted. Reads the plan
// calls possibly incomplete cannot rule a failed step out, so then every failed step in the context counts: a person
// asked once too often costs less than a write sent on a false nobody can vouch for.
func (r *runner) askOrSkip(ctx context.Context, a at) (bool, []failedStep, *store.StepResult) {
	if a.step.Condition == nil {
		return true, nil, nil
	}
	holds, failure := r.conditionHolds(ctx, a)
	if failure != nil {
		return false, nil, failure
	}
	if holds {
		return true, nil, nil
	}
	unread := a.frame.scope.failedReads(a.step.Condition.Reads, a.step.ReadsPartial)
	return len(unread) > 0, unread, nil
}

func requestText(a at, unread []failedStep) string {
	text := approvalText(a)
	if len(unread) == 0 {
		return text
	}
	paths := make([]string, 0, len(unread))
	for _, found := range unread {
		paths = append(paths, found.path)
	}
	return text + " (its condition reads a step that failed: " + strings.Join(paths, ", ") + ")"
}

func shownFailures(unread []failedStep) []any {
	shown := make([]any, 0, len(unread))
	for _, found := range unread {
		shown = append(shown, map[string]any{"path": found.path, "error": found.message})
	}
	return shown
}
