package engine

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/approved"
	"github.com/baori-ai/baori/runtime/internal/engine/expiry"
	"github.com/baori-ai/baori/runtime/internal/engine/listening"
	"github.com/baori-ai/baori/runtime/internal/engine/runlock"
	"github.com/baori-ai/baori/runtime/internal/engine/scope"
	"github.com/baori-ai/baori/runtime/internal/engine/slowtool"
	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/wakes"

	"github.com/baori-ai/baori/runtime/internal/bind"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// contextFor gives the full context a worker call carries for a step on the scope: every value set so far. It is the
// one seam every step's call takes its context through (W0).
func (r *runner) contextFor(s *scope.Scope) map[string]any {
	return s.Snapshot()
}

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
		approval.Shows = r.e.options.Tools.Addressed(r.stepAt(binding.Path), shown, binding.Input, senders)
	}
	return approval
}

func (r *runner) requestedValue(a at, approval store.Approval, failed []store.FailedStep) map[string]any {
	value := map[string]any{
		keyApproval: approval.ID, keyStep: ref(a), "approvers": approval.Approvers, "count": approval.Count,
		"via": a.step.Via, "policyVersion": r.top.Agent + "@" + r.top.Version,
	}
	bound := r.stepAt(approval.Binds)
	labelled := r.e.options.Tools.Labelled(bound, showsWithReasons(approval, failed), approval.Proposed)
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
	change, output := saved.Answered.Agreed, approved.Output(saved.Answered)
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
	binding, err := approved.Rebound(saved.Binding, answer.change, saved.Answered)
	if err != nil {
		return failureOf(err, 2)
	}
	res.Binding = binding
	r.custom(a, events.NameApprovalBound, map[string]any{
		keyApproval: saved.Answered.ID, keyOperation: saved.Binding.OperationID, keyDigest: binding.Digest,
		"conditionHolds": answer.holds,
	})
	return res
}

const keyExpiresAt = "expiresAt"

func approvalText(a at) string { return approved.Text(a.step, a.path) }

func deadlineWords(approval store.Approval) string { return approved.DeadlineWords(approval) }

// armApproval arms the wakes of an approval's reminder, escalation and deadline, once it is in the store.
func (e *Engine) armApproval(approval store.Approval) {
	e.arm(slog.String("approvalId", approval.ID), wakes.ForApproval(approval)...)
}

// settler settles what the expiry sweep and a late answer find due into the runs of this engine.
func (e *Engine) settler() expiry.Settler {
	return expiry.Settler{
		Store: e.options.Store, Board: &e.board, Runs: e.runs, Clock: e.options.Clock, Logger: e.options.Logger,
		Write: e.writeHanded, Resume: e.resume, Spawn: e.spawn,
	}
}

// WatchExpiry sweeps once a second through the clock until the context ends. It is not one of the runs the engine owns,
// so Wait and a synctest bubble never jump to a deadline. A run stops up to one second late, and an answer in that
// second is still refused, since the deadline check is in the store.
func (e *Engine) WatchExpiry(ctx context.Context) {
	e.settler().Watch(ctx, e.ExpireDue)
}

// ExpireDue tells people of every reminder and escalation that has come due, then stops every run whose approval is
// past its deadline, and every run parked at its budget past the park setting's wait, and removes the memory records
// past their date. At most once a third of the lease term it also resumes the running runs whose lease lapsed, so a run
// left by a guard that died and was started again inside the lease is picked up once that lease runs out (P3-04).
func (e *Engine) ExpireDue() error {
	now := e.options.Clock.Now()
	return e.settler().Due(now, func() []error {
		return []error{
			e.stopUnanswered(now), e.options.Memory.Sweep(context.Background(), now), e.Effects().Sweep(),
			e.resumeLapsedDue(now),
		}
	})
}

// resumeLapsedDue resumes the running runs nobody drives and whose lease lapsed, when a third of the lease term has
// passed since it last looked, and does nothing otherwise. Kept ticket answers stay for ResumeLapsed to give.
func (e *Engine) resumeLapsedDue(now time.Time) error {
	last := e.resumedAt.Load()
	if e.stopping.Load() || now.Sub(time.Unix(0, last)) < runlock.Term/3 {
		return nil
	}
	if !e.resumedAt.CompareAndSwap(last, now.UnixNano()) {
		return nil
	}
	for after := int64(0); ; {
		lapsed, next, err := e.options.Store.LapsedRuns(store.RunRunning, now, after, slowtool.Batch)
		if err != nil {
			return fmt.Errorf("listing the running runs whose lease lapsed: %w", err)
		}
		for _, runID := range lapsed {
			if e.runs.Free(runID) {
				e.resume(runID)
			}
		}
		if len(lapsed) < slowtool.Batch {
			return nil
		}
		after = next
	}
}

func (e *Engine) writeHanded(h listening.Handed) error {
	r, err := e.load(h.Approval.RunID)
	if err != nil {
		return err
	}
	if finalStatus(r.run.Status) {
		return nil
	}
	r.noteHanded(h)
	return r.failed()
}

// timedOut ends an approval nobody finished in time. The channel the agent names for failures hears why it stopped.
func (r *runner) timedOut(a at) store.StepResult {
	reason := approved.Reason(a.step)
	if action := r.top.OnFailed; action != nil && action.Action == plan.ActionAlert {
		r.saveOutbox(action.Via, "", "run "+r.run.ID+" of "+r.top.Agent+" stopped: "+reason)
	}
	return r.stoppedAt(a, reason)
}

// untilSiblingsEnd keeps a child paused for a person listening while its siblings work. What is handed to it is
// written here, under the drive's own lock: a nudge and it listens on, an expiry and the child runs again from its
// saved results, which stops it.
func (r *runner) untilSiblingsEnd(ctx context.Context, child at, outcome flow, work *listening.Siblings) flow {
	if outcome.kind != flowPause || outcome.status != store.RunWaiting {
		work.Done()
		return outcome
	}
	expired := func(h listening.Handed) flow {
		r.noteHanded(h)
		return r.runStep(ctx, child)
	}
	return listening.Await(ctx, &r.e.board, r.run.ID, child.path, work, r.noteHanded, expired, outcome)
}

// noteHanded writes the one event of what the store settled. An expiry is saved on its step for the drive to stop on; a
// reminder or an escalation tells the approval's own channels. A step the run does not hold fails the run.
func (r *runner) noteHanded(h listening.Handed) {
	saved, found := r.result(h.Approval.Path)
	if !found {
		r.fail(fmt.Errorf("run %s has no step at %s: %w", h.Approval.RunID, h.Approval.Path, store.ErrNotFound))
		return
	}
	a := r.atPath(h.Approval.Path, saved)
	if h.Nudge != "" {
		r.noteNudge(a, h)
		return
	}
	r.custom(a, events.NameApprovalExpired, approved.Expired(h.Approval, ref(a), approved.Reason(a.step)))
	r.tellCards(a, NoteExpired, h.Approval)
	saved.Answered = &h.Approval
	r.save(h.Approval.Path, saved)
}

// noteNudge writes approval.reminded or approval.escalated and tells the approval's channels. Escalation names
// escalateTo and makes nobody an approver. An approval answered while its nudge waited for the lock gets none.
func (r *runner) noteNudge(a at, h listening.Handed) {
	if current, err := r.e.options.Store.Approval(h.Approval.ID); err != nil || current.Status != store.ApprovalPending {
		return
	}
	name, words, note := events.NameApprovalReminded, "Reminder: ", NoteReminded
	value := map[string]any{keyApproval: h.Approval.ID, keyStep: ref(a), "waitingFor": listening.WaitingFor(h.Approval)}
	if h.Nudge == store.NudgeEscalate {
		escalateTo := append([]string{}, a.step.EscalateTo...)
		name, words, note = events.NameApprovalEscalated, "Escalated to "+strings.Join(escalateTo, ", ")+": ", NoteEscalated
		value["escalateTo"] = escalateTo
	}
	r.custom(a, name, value)
	r.tellChannels(a, r.outboxOnly(a.step.Via), words+approvalText(a)+deadlineWords(h.Approval))
	r.tellCards(a, note, h.Approval)
}
