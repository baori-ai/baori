package engine

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"

	"github.com/baori-ai/baori/runtime/internal/bind"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// runApproval asks people and pauses the run. With a binding it maps the bound write's whole input now, so what they
// approve is exactly what the write may later send.
func (r *runner) runApproval(ctx context.Context, a at) store.StepResult {
	shown, isObject := a.input.(map[string]any)
	read, failure := r.askOrSkip(ctx, a)
	if failure != nil {
		return *failure
	}
	if !read.ask {
		return r.skipApproval(a, read)
	}
	if !isObject && len(a.step.Shows) > 0 {
		return failureOf(fmt.Errorf("step %s shows values, and the worker's /map answer has no object of them", a.path), 1)
	}
	binding, bindFailure := r.bindWrite(ctx, a, shown)
	if bindFailure != nil {
		return *bindFailure
	}
	approval := r.newApproval(a, shown, binding)
	approval.FailedSteps = read.failed
	approval.FalseNotTrusted = read.reason
	if err := r.e.options.Store.CreateApproval(approval); err != nil {
		return failureOf(fmt.Errorf("recording the approval: %w", err), 1)
	}
	r.e.armApproval(approval)
	r.custom(a, events.NameApprovalRequested, r.requestedValue(a, approval, read.failed))
	r.tellChannels(a, r.outboxOnly(a.step.Via), requestText(a, approval, read.failed))
	r.tellCards(a, NoteRequested, approval)
	return store.StepResult{Status: events.StatusWaiting, Attempt: 1, Binding: binding}
}

func approvalText(a at) string {
	if a.step.Title != "" {
		return a.step.Title
	}
	return "An approval is waiting: " + a.path
}

// bindWrite maps the bound write with this approval's shown values in the context, since its mapping reads them.
func (r *runner) bindWrite(ctx context.Context, a at, shown map[string]any) (*store.Binding, *store.StepResult) {
	if a.step.Binds == "" {
		return nil, nil
	}
	mapContext := a.frame.scope.Snapshot()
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

// boundCandidates finds the writes an approval binds; a step that is no write is passed over in both searches, so it
// never takes the binding from a write of the same name. The exact path wins, at each level from the approval's group
// outwards, so a same-named nested step never takes the binding from the real write. Only when no level has one does it
// look deeper, and with two there it cannot tell which one the people would be approving: the approval fails, and both
// count as bound by it, so neither may run on the strength of a failure that named neither.
func (r *runner) boundCandidates(approvalPath, binds string) []string {
	levels := r.levelsOf(approvalPath)
	for _, prefix := range levels {
		if exact := plan.Join(prefix, binds); isWrite(r.stepAt(exact)) {
			return []string{exact}
		}
	}
	for _, prefix := range levels {
		if nested := r.nestedUnder(prefix, binds); len(nested) > 0 {
			return nested
		}
	}
	return nil
}

// levelsOf lists the groups around a step, innermost first. An agent step ends them: a sub-agent has a plan of its own.
func (r *runner) levelsOf(path string) []string {
	levels := []string{}
	for prefix := parentPath(path); ; prefix = parentPath(prefix) {
		levels = append(levels, prefix)
		if r.isAgent(prefix) || prefix == "" {
			return levels
		}
	}
}

func (r *runner) stepAt(path string) *plan.Step {
	var step *plan.Step
	path = plan.StepPathOf(path)
	plan.Walk(r.top, func(found string, s *plan.Step) {
		if found == path {
			step = s
		}
	})
	return step
}

func isWrite(s *plan.Step) bool {
	return s != nil && s.Kind == plan.KindTool && s.Access == plan.AccessWrite
}

func (r *runner) isAgent(path string) bool {
	s := r.stepAt(path)
	return s != nil && s.Kind == plan.KindAgent
}

// nestedUnder finds the writes by this id below a level, leaving out what lies inside a sub-agent.
func (r *runner) nestedUnder(prefix, id string) []string {
	found := []string{}
	plan.Walk(r.top, func(path string, s *plan.Step) {
		if s.ID == id && isWrite(s) && (prefix == "" || strings.HasPrefix(path, prefix+".")) && !r.insideAgent(prefix, path) {
			found = append(found, path)
		}
	})
	return found
}

func (r *runner) insideAgent(prefix, path string) bool {
	for at := parentPath(path); at != prefix && at != ""; at = parentPath(at) {
		if r.isAgent(at) {
			return true
		}
	}
	return false
}

func parentPath(path string) string {
	at := strings.LastIndex(path, ".")
	if at < 0 {
		return ""
	}
	return path[:at]
}

// approvalsBinding lists every approval step in the plan that binds a write path.
func (r *runner) approvalsBinding(writePath string) []string {
	found := []string{}
	plan.Walk(r.top, func(path string, s *plan.Step) {
		if s.Kind == plan.KindApproval && s.Binds != "" && slices.Contains(r.boundCandidates(path, s.Binds), writePath) {
			found = append(found, path)
		}
	})
	return found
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
		object, ok := r.e.options.Tools.Filled(r.stepAt(req.Path), answer.Input).(map[string]any)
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
	}
	approval.ExpiresAt, approval.RemindAt = r.dueAfter(a.step.Within), r.dueAfter(a.step.RemindAfter)
	approval.EscalateAt, approval.RemindAgainAt = r.dueAfter(a.step.EscalateAfter), r.dueAfter(a.step.RemindAgainAfter)
	if binding != nil {
		approval.Binds = binding.Path
		approval.OperationID = binding.OperationID
		approval.Digest = binding.Digest
		approval.Proposed = binding.Input
		senders := connections.Senders{Table: r.e.options.Connections, Person: r.run.Actor.Person()}
		approval.Shows = r.e.options.Tools.Addressed(r.stepAt(binding.Path), shown, binding.Input, senders)
	}
	return approval
}

func (r *runner) requestedValue(a at, approval store.Approval, failed []store.FailedStep) map[string]any {
	value := map[string]any{
		keyApproval: approval.ID, keyStep: ref(a), "approvers": approval.Approvers, "count": approval.Count,
		"via": a.step.Via, "policyVersion": r.top.Agent + "@" + r.top.Version,
	}
	labelled := r.e.options.Tools.Labelled(r.stepAt(approval.Binds), showsWithReasons(approval, failed), approval.Proposed)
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

func (r *runner) boundRef(path string) *events.StepRef {
	bound := r.atPath(path, store.StepResult{})
	return ref(bound)
}

// resumeApproval finishes an approval that has its answers, on the drive after the pause, where the context is whole.
func (r *runner) resumeApproval(ctx context.Context, a at, saved store.StepResult) flow {
	current := a
	current.span = saved.SpanID
	current.started = saved.Started
	current.input = saved.Input
	r.emitStarted(current, 2)
	approval := saved.Answered
	if approval.Status == store.ApprovalDeclined {
		return r.conclude(ctx, current, r.declined(current, approval))
	}
	if approval.Status == store.ApprovalExpired {
		return r.conclude(ctx, current, r.timedOut(current))
	}
	return r.conclude(ctx, current, r.approved(ctx, current, saved))
}

func (r *runner) declined(a at, approval *store.Approval) store.StepResult {
	return r.stoppedAt(a, "declined by "+approval.Answers[len(approval.Answers)-1].By)
}

// stoppedAt ends an approval that will send nothing, with what its otherwise says: a decline and a deadline alike.
func (r *runner) stoppedAt(a at, reason string) store.StepResult {
	s := a.step
	if s.Otherwise != nil && s.Otherwise.Action == plan.ActionAlert {
		r.saveOutbox(s.Otherwise.Via, a.path, reason)
	}
	return store.StepResult{Status: events.StatusStopped, Attempt: 2, StoppedBy: ref(a), Error: reason}
}

func (r *runner) approved(ctx context.Context, a at, saved store.StepResult) store.StepResult {
	approval := saved.Answered
	change := approval.Agreed
	names := make([]any, 0, len(approval.Answers))
	comment := ""
	for _, answer := range approval.Answers {
		names = append(names, answer.By)
		if answer.Comment != "" {
			comment = answer.Comment
		}
	}
	output := bind.Apply(approval.Shows, change)
	maps.Copy(output, map[string]any{"approved": true, "by": names, "comment": comment})
	a.frame.scope.Set(a.key, output, false)
	holds := true
	if len(change) > 0 && a.step.Condition != nil {
		answer, failure := r.conditionHolds(ctx, a)
		if failure != nil {
			failed := *failure
			failed.Attempt = 2
			return failed
		}
		holds = answer
	}
	return r.bound(a, saved, boundAnswer{output: output, change: change, holds: holds})
}

type boundAnswer struct {
	output map[string]any
	change map[string]any
	holds  bool
}

func (r *runner) bound(a at, saved store.StepResult, answer boundAnswer) store.StepResult {
	res := store.StepResult{Status: events.StatusDone, Attempt: 2, Output: answer.output}
	if saved.Binding == nil {
		return res
	}
	final := bind.Apply(saved.Binding.Input, answer.change)
	digest, err := bind.Digest(final)
	if err != nil {
		return failureOf(err, 2)
	}
	res.Binding = &store.Binding{
		Path: saved.Binding.Path, OperationID: saved.Binding.OperationID, Digest: digest, Input: final,
		Unordered: stepplan.Unordered(saved.Answered),
	}
	r.custom(a, events.NameApprovalBound, map[string]any{
		keyApproval: saved.Answered.ID, keyOperation: saved.Binding.OperationID, keyDigest: digest,
		"conditionHolds": answer.holds,
	})
	return res
}
