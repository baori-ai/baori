package engine

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/bind"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// keyFailedSteps holds, in the shows of an approval.requested event, the failed steps behind a false the guard did not
// trust. It sits only in the event, never in what the person approves, and the dot keeps it apart from a field of an
// author's show.
const keyFailedSteps = "baori.failedSteps"

// keyFalseNotTrusted holds, beside it, the sentence saying why the check in the plan did not settle a false.
const keyFalseNotTrusted = "baori.falseNotTrusted"

// neverRan is what a step that has no error of its own says for itself: the group around it failed first.
const neverRan = "it did not run"

// failedSteps lists what has failed in the whole run so far, at any depth, in plan order. It reads only the saved
// results, so a resume finds the same steps, including inside a failed group, whose children are not replayed.
func (r *runner) failedSteps() []store.FailedStep {
	return r.failedAmong(r.top.Steps, "", false)
}

func (r *runner) failedAmong(steps []plan.Step, path string, cutOff bool) []store.FailedStep {
	found := []store.FailedStep{}
	for i := range steps {
		found = append(found, r.failedAt(&steps[i], plan.Join(path, steps[i].ID), cutOff)...)
	}
	return found
}

// failedAt lists what has failed at a step and under it. A skipped step has nothing under it. A step whose fallback
// answered has not failed, though a child that failed inside it has. cutOff says a group around this step failed, so a
// step with no result never got to run; elsewhere no result only means its turn has not come.
func (r *runner) failedAt(s *plan.Step, path string, cutOff bool) []store.FailedStep {
	res, ran := r.result(path)
	if ran && res.Status == events.StatusSkipped {
		return nil
	}
	found := []store.FailedStep{}
	missed := !ran && cutOff
	fell := ran && hasFailed(res.Status) && !r.fallbackAnswered(s, path)
	if missed {
		found = append(found, store.FailedStep{Path: path, Error: neverRan})
	}
	if fell {
		found = append(found, store.FailedStep{Path: path, Error: res.Error})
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
func (r *runner) askOrSkip(ctx context.Context, a at) (approvalRead, *store.StepResult) {
	if a.step.Condition == nil {
		return approvalRead{ask: true}, nil
	}
	context := a.frame.scope.Snapshot()
	holds, failure := r.conditionOn(ctx, a, func() map[string]any { return context })
	if failure != nil {
		return approvalRead{}, failure
	}
	if holds {
		return approvalRead{ask: true}, nil
	}
	read := approvalRead{failed: r.failedSteps(), context: context, reason: r.falseReason(a, context)}
	if len(read.failed) > 0 || read.reason != "" {
		read.ask = true
		return read, nil
	}
	return r.holdToTheLine(ctx, a, read)
}

// approvalRead is what reading an approval's condition came to. The context is the one its false was given, so a
// sibling saving after that cannot bind a value the false never saw.
type approvalRead struct {
	ask     bool
	failed  []store.FailedStep
	context map[string]any
	reason  string
	binding *store.Binding
}

// skipApproval records what a skip cleared: the bound write's whole input, as the false saw it, under the same digest
// and execute-time check as an answer. The record stays in the saved results and adds no event. It ties the skip to the
// send, and does not prove the false was true. When the input cannot be worked out nobody was asked, so the failure is
// all anyone sees: it names the approval and what it could not read.
func (r *runner) skipApproval(a at, read approvalRead) store.StepResult {
	r.custom(a, events.NameApprovalSkipped, map[string]any{keyStep: ref(a), keyReason: a.step.Condition.Label})
	return store.StepResult{Status: events.StatusSkipped, Attempt: 1, Output: skipOutput(a), Binding: read.binding}
}

func skipOutput(a at) map[string]any {
	shown, _ := a.input.(map[string]any)
	return bind.Apply(shown, map[string]any{"approved": true, "skipped": true})
}

func (r *runner) skipBinding(ctx context.Context, a at, seen map[string]any) (*store.Binding, *store.StepResult) {
	mapContext := maps.Clone(seen)
	mapContext[a.key] = skipOutput(a)
	bound, failure := r.mapBound(ctx, a, mapContext)
	if failure != nil {
		failed := *failure
		failed.Error = fmt.Sprintf("the approval at %s was skipped and cannot bind its write: %s", a.path, failure.Error)
		return nil, &failed
	}
	bound.Skipped = true
	return bound, nil
}

// conditionalGroupBinding refuses an approval inside a group with a condition when the write it binds lies outside that
// group. A false there would skip the approval without its having run, with nothing to hold the write to.
func conditionalGroupBinding(p *plan.Plan) error {
	r := &runner{top: p}
	var found error
	plan.Walk(p, func(path string, s *plan.Step) {
		if found == nil && s.Kind == plan.KindApproval && s.Binds != "" {
			found = r.groupCanSkip(path, s)
		}
	})
	return found
}

func (r *runner) groupCanSkip(path string, s *plan.Step) error {
	for _, level := range r.levelsOf(path) {
		group := r.stepAt(level)
		if group == nil || group.Condition == nil {
			continue
		}
		outside := func(write string) bool { return !strings.HasPrefix(write, level+".") }
		if slices.ContainsFunc(r.boundCandidates(path, s.Binds), outside) {
			return fmt.Errorf("%w: %s binds %s outside the %s group, whose condition can skip it; "+
				"move the approval or the write", ErrRefused, plan.SentenceName(s.ID), s.Binds, group.ID)
		}
	}
	return nil
}

// showsWithReasons lays the reasons a false was not trusted over a copy of the shows, under keys no author's field has.
func showsWithReasons(approval store.Approval, failed []store.FailedStep) map[string]any {
	shows := map[string]any{}
	maps.Copy(shows, approval.Shows)
	if len(failed) > 0 {
		shows[keyFailedSteps] = shownFailures(failed)
	}
	if approval.FalseNotTrusted != "" {
		shows[keyFalseNotTrusted] = approval.FalseNotTrusted
	}
	return shows
}

func requestText(a at, approval store.Approval, failed []store.FailedStep) string {
	text := approvalText(a) + deadlineWords(approval)
	if approval.FalseNotTrusted != "" {
		text += " (" + approval.FalseNotTrusted + ")"
	}
	if len(failed) == 0 {
		return text
	}
	paths := make([]string, 0, len(failed))
	for _, found := range failed {
		paths = append(paths, found.Path)
	}
	return text + " (a step in this run failed: " + strings.Join(paths, ", ") + ")"
}

func shownFailures(failed []store.FailedStep) []any {
	shown := make([]any, 0, len(failed))
	for _, found := range failed {
		shown = append(shown, map[string]any{"path": found.Path, "error": found.Error})
	}
	return shown
}
