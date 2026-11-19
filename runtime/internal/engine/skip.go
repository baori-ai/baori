package engine

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/bind"
	"github.com/baori-ai/baori/runtime/internal/engine/check"
	"github.com/baori-ai/baori/runtime/internal/engine/planpath"
	"github.com/baori-ai/baori/runtime/internal/engine/scope"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const noBindsSentence = "this approval binds no write, so a skip would hold nothing"

// liveSentence is why a false is not trusted in live mode: a guard reading data cannot tell a true value from a false
// one, so where real money moves a person is always asked (D-01M6ZF33EQJEYSTNWR43H4FD3N).
const liveSentence = "the guard is live, so a false on the condition does not skip asking a person"

// wasSkipped says an approval left nobody answering, by its own false or a false on a group around it.
const wasSkipped = "was skipped"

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
	if reason := r.changedWithoutOrder(a); reason != "" {
		return approvalRead{ask: true, reason: reason}, nil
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
	if read.reason == "" && r.e.options.Mode == ModeLive {
		read.reason = liveSentence
	}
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
	for _, level := range planpath.Levels(r.top, path) {
		group := planpath.StepAt(r.top, level)
		if group == nil || group.Condition == nil {
			continue
		}
		outside := func(write string) bool { return !strings.HasPrefix(write, level+".") }
		if slices.ContainsFunc(planpath.Candidates(r.top, path, s.Binds), outside) {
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

// falseReason says why a false from the worker cannot stand by the check alone, or nothing when the guard agrees.
func (r *runner) falseReason(a at, values map[string]any) string {
	judged := a.step.Condition.Check
	if judged == nil {
		return "the guard could not confirm the worker's false, as this condition has no check it can read"
	}
	own := check.Evaluate(judged, values)
	if own == check.True {
		read, _ := scope.LookupIn(values, judged.Read)
		return fmt.Sprintf("the worker answered false, but %s is %s, so the guard reads %s as true",
			judged.Read, check.ValueWords(read), check.Words(judged))
	}
	if own == check.CannotTell {
		return "the guard could not tell from " + judged.Read + " whether the worker's false is right"
	}
	if a.frame.scope.ReadsUntrusted([]string{judged.Read}) {
		return judged.Read + " holds outside content, so the guard does not rely on the worker's false"
	}
	return ""
}

// holdToTheLine maps what a skip would clear and holds every number in it to the line of an upper check, then every
// value in it to what the false was given (valueSeenReason). Either one asks people, since a false on the condition
// says nothing about a write beyond what the condition judged. A false on an approval with no binds clears nothing a
// send could later be held to, so it asks too.
func (r *runner) holdToTheLine(ctx context.Context, a at, read approvalRead) (approvalRead, *store.StepResult) {
	if a.step.Binds == "" {
		read.ask = true
		read.reason = noBindsSentence
		return read, nil
	}
	binding, failure := r.skipBinding(ctx, a, read.context)
	if failure != nil {
		return read, failure
	}
	held := read
	held.binding = binding
	judged := a.step.Condition.Check
	if field, value, crossed := check.CrossesLine(judged, binding.Input); crossed {
		held.ask = true
		held.reason = fmt.Sprintf("the write's %s is %s, which crosses %s%s",
			field, check.ValueWords(value), check.LineMarker, check.Words(judged))
		return held, nil
	}
	if reason := check.ValueSeenReason(binding.Input, read.context); reason != "" {
		held.ask = true
		held.reason = reason
	}
	return held, nil
}

// heldToTheLinesAround refuses a write no approval binds, at its own path or up its path, in two cases. Beside an
// approval in a parallel group with no finished answer from a person, it is refused whatever the approval's check
// (D-01M6PVBY98YKS4CK21FN66GZEW). After an upper check earlier in plan order that was skipped or failed, it is refused
// when a number in it crosses the line. It reads the plan, since a sibling's saved result may not exist yet when this
// write starts.
func (w *writer) heldToTheLinesAround() error {
	for origin := w.a.path; origin != ""; origin = planpath.Parent(origin) {
		if len(planpath.Approvals(w.r.top, origin)) > 0 {
			return nil
		}
	}
	earlier := true
	var refusal error
	plan.Walk(w.r.top, func(path string, s *plan.Step) {
		if path == w.a.path {
			earlier = false
		}
		if refusal == nil && s.Kind == plan.KindApproval {
			refusal = w.heldToTheLineAt(path, s, earlier)
		}
	})
	return refusal
}

func (w *writer) heldToTheLineAt(path string, s *plan.Step, earlier bool) error {
	beside := w.r.besideInParallel(path, w.a.path)
	words := w.r.nobodyAnswered(path, earlier, beside)
	if words == "" {
		return nil
	}
	if judged := check.SkippedCheck(s); judged != nil {
		if field, value, crossed := check.CrossesLine(judged, w.a.input); crossed {
			return fmt.Errorf("the approval at %s %s, and this write's %s is %s, which crosses %s%s",
				path, words, check.FieldWords(field), check.ValueWords(value), check.LineMarker, check.Words(judged))
		}
	}
	if beside {
		return fmt.Errorf("the approval at %s %s, and this write runs beside it with no approval of its own",
			path, words)
	}
	if words == wasSkipped {
		return fmt.Errorf("the approval at %s %s, and nobody answered for this write, which no approval binds",
			path, words)
	}
	return nil
}

// nobodyAnswered says how an approval leaves a write with no person's answer behind it, or nothing when it does not.
func (r *runner) nobodyAnswered(path string, earlier, beside bool) string {
	approval, _ := r.result(path)
	if r.leftBySkip(path, approval, earlier, beside) {
		return wasSkipped
	}
	if approval.Status == events.StatusFailed && earlier {
		return "failed, so no person's answer stands"
	}
	if approval.Status != events.StatusDone && beside {
		return "has no answer from a person yet"
	}
	return ""
}

// leftBySkip tells whether a skip, by the approval's own false or by a group's, leaves a write after it or beside it
// with nobody answering.
func (r *runner) leftBySkip(path string, approval store.StepResult, earlier, beside bool) bool {
	if approval.Binding != nil && approval.Binding.Skipped && (earlier || beside) {
		return true
	}
	return earlier && r.skippedByAGroup(path)
}

// skippedByAGroup tells whether a false on a group around an approval skipped it, so it never ran and holds nothing.
func (r *runner) skippedByAGroup(path string) bool {
	for group := planpath.Parent(path); group != ""; group = planpath.Parent(group) {
		if res, ran := r.result(group); ran && res.Status == events.StatusSkipped {
			return true
		}
	}
	return false
}

// refusedAfterASkip refuses a write fallback of a write whose approvals were skipped, whatever its fields: nobody
// answered, and a false cleared only the bound write's own input (D-01M6ZF33EQJEYSTNWR43H4FD3N). A fallback under an
// approval a person answered is left to what the person approved.
func (w *writer) refusedAfterASkip(origin string) error {
	skipped := ""
	for _, path := range planpath.Approvals(w.r.top, origin) {
		approval, _ := w.r.result(path)
		if approval.Binding == nil || !approval.Binding.Skipped {
			return nil
		}
		skipped = cmp.Or(skipped, path)
	}
	if skipped == "" {
		return nil
	}
	return fmt.Errorf("the approval at %s was skipped, and nobody answered for this fallback of %s", skipped, origin)
}
