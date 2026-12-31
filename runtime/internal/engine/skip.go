package engine

import (
	"cmp"
	"context"
	"fmt"
	"maps"

	"github.com/baori-ai/baori/runtime/internal/bind"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine/approved"
	"github.com/baori-ai/baori/runtime/internal/engine/check"
	"github.com/baori-ai/baori/runtime/internal/engine/restore"
	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

const noBindsSentence = "this approval binds no write, so a skip would hold nothing"

// liveSentence is why a false is not trusted in live mode: a guard reading data cannot tell a true value from a false
// one, so where real money moves a person is always asked (D-01M6ZF33EQJEYSTNWR43H4FD3N).
const liveSentence = "the guard is live, so a false on the condition does not skip asking a person"

// wasSkipped says an approval left nobody answering, by its own false or a false on a group around it.
const wasSkipped = "was skipped"

func hasFailed(status string) bool {
	return status == events.StatusFailed || status == store.StepRefused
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
	context := r.contextFor(a.frame.scope)
	holds, failure := r.conditionOn(ctx, a, func() map[string]any { return context })
	if failure != nil {
		return approvalRead{}, failure
	}
	if holds {
		return approvalRead{ask: true}, nil
	}
	read := approvalRead{failed: restore.Failed(r.result, r.top.Steps), context: context}
	read.reason = check.FalseReason(a.step.Condition.Check, context, a.frame.scope.ReadsUntrusted)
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
	for origin := w.a.path; origin != ""; origin = parentPath(origin) {
		if len(w.r.approvalsBinding(origin)) > 0 {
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
	for group := parentPath(path); group != ""; group = parentPath(group) {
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
	for _, path := range w.r.approvalsBinding(origin) {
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

// bindWrite maps the bound write with this approval's shown values in the context, since its mapping reads them.
func (r *runner) bindWrite(ctx context.Context, a at, shown map[string]any) (*store.Binding, *store.StepResult) {
	if a.step.Binds == "" {
		return nil, nil
	}
	mapContext := r.contextFor(a.frame.scope)
	mapContext[a.key] = shown
	binding, failure := r.mapBound(ctx, a, mapContext)
	if failure != nil {
		return nil, failure
	}
	binding.OperationID = r.operationFor(binding.Path)
	return binding, nil
}

// mapBound maps the one write an approval binds on the given context and digests the input: the one binding path of an
// answered approval and a skipped one.
func (r *runner) mapBound(ctx context.Context, a at, mapContext map[string]any) (*store.Binding, *store.StepResult) {
	path := r.boundPath(a)
	if path == "" {
		failure := failureOf(fmt.Errorf("step %s binds %s, and no one write by that id is in reach", a.path, a.step.Binds), 1)
		return nil, &failure
	}
	proposed, failure := r.proposedInput(ctx, a, wire.MapRequest{Agent: r.top.Agent, Path: path, Context: mapContext})
	if failure != nil {
		return nil, failure
	}
	digest, err := bind.Digest(proposed)
	if err != nil {
		failed := failureOf(err, 1)
		return nil, &failed
	}
	return &store.Binding{Path: path, Digest: digest, Input: proposed}, nil
}

// boundPath is the one write an approval binds, or nothing when it has none or cannot tell which it is.
func (r *runner) boundPath(a at) string {
	candidates := r.boundCandidates(a.path, a.step.Binds)
	if len(candidates) == 1 {
		return candidates[0]
	}
	return ""
}

func (r *runner) proposedInput(
	ctx context.Context, a at, req wire.MapRequest,
) (map[string]any, *store.StepResult) {
	var proposed map[string]any
	res := r.retrying(ctx, a, func(ctx context.Context, _ int) (store.StepResult, error) {
		answer, err := r.worker().Map(ctx, req)
		if err != nil {
			return store.StepResult{}, err
		}
		told, err := r.told(req.Path, r.e.options.Tools.Filled(r.stepAt(req.Path), answer.Input))
		if err != nil {
			return store.StepResult{}, err
		}
		object, ok := told.(map[string]any)
		if !ok {
			return store.StepResult{}, fmt.Errorf("step %s binds a write whose input is not an object", a.path)
		}
		proposed = object
		return store.StepResult{Status: events.StatusDone}, nil
	})
	if res.Status != events.StatusDone {
		return nil, &res
	}
	return proposed, nil
}

func (r *runner) newApproval(a at, shown map[string]any, binding *store.Binding) store.Approval {
	approval := store.Approval{
		ID: "apr_" + r.e.options.IDs.Hex(stepplan.IDSize), RunID: r.run.ID, Path: a.path, Approvers: a.step.Approvers,
		Count: max(a.step.Count, 1), CanChange: a.step.CanChange, Status: store.ApprovalPending, Shows: shown,
		ChangeKinds: maps.Clone(a.step.ChangeKinds),
	}
	now := r.e.options.Clock.Now()
	approval.ExpiresAt, approval.RemindAt = approved.Due(now, a.step.Within), approved.Due(now, a.step.RemindAfter)
	approval.EscalateAt = approved.Due(now, a.step.EscalateAfter)
	approval.RemindAgainAt = approved.Due(now, a.step.RemindAgainAfter)
	if binding != nil {
		approval.Binds = binding.Path
		approval.OperationID = binding.OperationID
		approval.Digest = binding.Digest
		approval.Proposed = binding.Input
		senders := connections.Senders{Table: r.e.options.Connections, Person: r.run.Actor.Person()}
		addressed := r.e.options.Tools.Addressed(r.stepAt(binding.Path), shown, binding.Input, senders)
		approval.Shows = r.e.teller().Shown(r.top, binding.Path, addressed, binding.Input)
	}
	return approval
}

func (r *runner) requestedValue(a at, approval store.Approval, failed []store.FailedStep) map[string]any {
	value := map[string]any{
		keyApproval: approval.ID, keyStep: ref(a), "approvers": approval.Approvers, "count": approval.Count,
		"via": a.step.Via, "policyVersion": r.top.Agent + "@" + r.top.Version,
	}
	bound := r.stepAt(approval.Binds)
	labelled := r.e.options.Tools.Labelled(bound, approved.ShowsWithReasons(approval, failed), approval.Proposed)
	if approval.Shows != nil || len(labelled) > 0 {
		value["shows"] = labelled
	}
	if len(approval.CanChange) > 0 {
		value["canChange"] = approval.CanChange
	}
	if !a.step.Within.IsZero() {
		value["within"] = a.step.Within.Value.Milliseconds()
		value[keyExpiresAt] = approval.ExpiresAt.UnixMilli()
	}
	if approval.Binds != "" {
		maps.Copy(value, map[string]any{
			"binds": r.boundRef(approval.Binds), keyOperation: approval.OperationID,
			keyDigest: approval.Digest, "proposed": approval.Proposed,
		})
	}
	return value
}
