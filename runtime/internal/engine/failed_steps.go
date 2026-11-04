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

// failedStep is a step of the run that has failed so far.
type failedStep struct {
	path    string
	message string
}

// failedSteps lists what has failed in the whole run so far, at any depth, in plan order. It reads only the saved
// results, so a resume finds the same steps, including inside a failed group, whose children are not replayed.
func (r *runner) failedSteps() []failedStep {
	return r.failedAmong(r.top.Steps, "", false)
}

func (r *runner) failedAmong(steps []plan.Step, path string, cutOff bool) []failedStep {
	found := []failedStep{}
	for i := range steps {
		found = append(found, r.failedAt(&steps[i], plan.Join(path, steps[i].ID), cutOff)...)
	}
	return found
}

// failedAt lists what has failed at a step and under it. A skipped step has nothing under it. A step whose fallback
// answered has not failed, though a child that failed inside it has. cutOff says a group around this step failed, so a
// step with no result never got to run; elsewhere no result only means its turn has not come.
func (r *runner) failedAt(s *plan.Step, path string, cutOff bool) []failedStep {
	res, ran := r.result(path)
	if ran && res.Status == events.StatusSkipped {
		return nil
	}
	found := []failedStep{}
	missed := !ran && cutOff
	fell := ran && hasFailed(res.Status) && !r.fallbackAnswered(s, path)
	if missed {
		found = append(found, failedStep{path: path, message: neverRan})
	}
	if fell {
		found = append(found, failedStep{path: path, message: res.Error})
	}
	found = append(found, r.failedAmong(childrenOf(s), path, missed || fell)...)
	if s.OrUse != nil {
		found = append(found, r.failedAt(s.OrUse, plan.Join(path, s.OrUse.ID), false)...)
	}
	return found
}

func childrenOf(s *plan.Step) []plan.Step {
	if s.Plan != nil {
		return s.Plan.Steps
	}
	return s.Steps
}

func hasFailed(status string) bool {
	return status == events.StatusFailed || status == store.StepRefused
}

// fallbackAnswered tells whether a step's fallback ran to an answer. One that was skipped, failed or is still running
// has answered nothing.
func (r *runner) fallbackAnswered(s *plan.Step, path string) bool {
	if s.OrUse == nil {
		return false
	}
	res, ran := r.result(plan.Join(path, s.OrUse.ID))
	return ran && res.Status == events.StatusDone
}

// askOrSkip reads an approval's condition: whether the approval goes to its approvers, and the failed steps to show
// them when only a false stands in the way (FR-52). Once any step in the run has failed, a false is not trusted,
// whatever the condition reads: what it reads may hold a step that failed, directly or through another step, and no
// list of reads can rule that out (D-01M6K15JPFEF379KNQ0NFN6XQV).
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
	failed := r.failedSteps()
	return len(failed) > 0, failed, nil
}

func requestText(a at, failed []failedStep) string {
	text := approvalText(a)
	if len(failed) == 0 {
		return text
	}
	paths := make([]string, 0, len(failed))
	for _, found := range failed {
		paths = append(paths, found.path)
	}
	return text + " (a step in this run failed: " + strings.Join(paths, ", ") + ")"
}

func shownFailures(failed []failedStep) []any {
	shown := make([]any, 0, len(failed))
	for _, found := range failed {
		shown = append(shown, map[string]any{"path": found.path, "error": found.message})
	}
	return shown
}
