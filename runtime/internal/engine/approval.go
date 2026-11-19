package engine

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/control"
	"github.com/baori-ai/baori/runtime/internal/engine/listening"
	"github.com/baori-ai/baori/runtime/internal/engine/planpath"
	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/wakes"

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
	candidates := planpath.Candidates(r.top, a.path, a.step.Binds)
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
		object, ok := r.e.options.Tools.Filled(planpath.StepAt(r.top, req.Path), answer.Input).(map[string]any)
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
		approval.Shows = r.e.options.Tools.Addressed(planpath.StepAt(r.top, binding.Path), shown, binding.Input, senders)
	}
	return approval
}

func (r *runner) requestedValue(a at, approval store.Approval, failed []store.FailedStep) map[string]any {
	value := map[string]any{
		keyApproval: approval.ID, keyStep: ref(a), "approvers": approval.Approvers, "count": approval.Count,
		"via": a.step.Via, "policyVersion": r.top.Agent + "@" + r.top.Version,
	}
	bound := planpath.StepAt(r.top, approval.Binds)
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

const (
	keyExpiresAt  = "expiresAt"
	expirySweep   = time.Second
	deadlineShape = "2 January 2006 15:04 UTC"
)

// deadlineWords says the deadline in an approval's channel message, or nothing when it has none.
func deadlineWords(approval store.Approval) string {
	if approval.ExpiresAt.IsZero() {
		return ""
	}
	return " (answer by " + approval.ExpiresAt.UTC().Format(deadlineShape) + ")"
}

// dueAfter is when a duration of an approval comes due, set once at creation, or zero when the plan gives none.
func (r *runner) dueAfter(d plan.Duration) time.Time {
	if d.IsZero() {
		return time.Time{}
	}
	return r.e.options.Clock.Now().Add(d.Value).UTC()
}

// armApproval arms the wakes of an approval's reminder, escalation and deadline, once it is in the store.
func (e *Engine) armApproval(approval store.Approval) {
	e.arm(slog.String("approvalId", approval.ID), wakes.ForApproval(approval)...)
}

// WatchExpiry sweeps once a second through the clock until the context ends. It is not one of the runs the engine owns,
// so Wait and a synctest bubble never jump to a deadline. A run stops up to one second late, and an answer in that
// second is still refused, since the deadline check is in the store.
func (e *Engine) WatchExpiry(ctx context.Context) {
	for e.options.Clock.Sleep(ctx, expirySweep) == nil {
		if err := e.ExpireDue(); err != nil {
			e.options.Logger.Error("the expiry sweep failed", slog.Any("error", err))
		}
	}
}

// ExpireDue tells people of every reminder and escalation that has come due, then stops every run whose approval is
// past its deadline, and every run parked at its budget past the park setting's wait, and removes the memory records
// past their date.
func (e *Engine) ExpireDue() error {
	pending, err := e.options.Store.PendingApprovals()
	if err != nil {
		return fmt.Errorf("listing the approvals: %w", err)
	}
	now := e.options.Clock.Now()
	found := []error{}
	for _, due := range control.Dues(e.options.Store, pending, now) {
		found = append(found, e.nudge(due.ID, due.NudgeAt), e.expire(due.ID, now))
	}
	found = append(found, e.stopUnanswered(now), e.options.Memory.Sweep(context.Background(), now), e.Effects().Sweep())
	return errors.Join(found...)
}

// refuseLate stops the run a late answer found still open, so the outcome does not wait for the sweep, and hands back
// the refusal at once, whatever the run is doing. A failure to stop it is logged: the answer is refused whatever
// happens next.
func (e *Engine) refuseLate(approvalID string, at time.Time, refusal error) error {
	if err := e.expire(approvalID, at); err != nil {
		e.options.Logger.Error("a late answer could not stop its run",
			slog.String("approvalId", approvalID), slog.Any("error", err))
	}
	return refusal
}

// expire sets an approval past its deadline in the store, whose compare-and-set lets one caller win, then has the run
// stop without waiting on its lock (FR-44).
func (e *Engine) expire(approvalID string, at time.Time) error {
	approval, moved, err := e.options.Store.ExpireApproval(approvalID, at)
	if err != nil {
		return fmt.Errorf("expiring an approval: %w", err)
	}
	if !moved {
		return nil
	}
	return e.settle(listening.Handed{Approval: approval})
}

// nudge marks a pending approval's reminder and escalation that are due, each once in the store, then tells people of
// them without waiting on the run's lock.
func (e *Engine) nudge(approvalID string, at time.Time) error {
	approval, marked, err := e.options.Store.NudgeApproval(approvalID, at)
	if err != nil {
		return fmt.Errorf("nudging an approval: %w", err)
	}
	found := []error{}
	for _, kind := range marked {
		found = append(found, e.settle(listening.Handed{Approval: approval, Nudge: kind}))
	}
	return errors.Join(found...)
}

// settle writes what the store settled under a free lock, hands it to the busy drive, or retries it each second.
func (e *Engine) settle(h listening.Handed) error {
	if took, err := e.writeIfFree(h); took {
		return err
	}
	if !e.board.HandOff(h) {
		e.spawn(func(ctx context.Context) { e.retrySettle(ctx, h) })
	}
	return nil
}

// writeIfFree writes it when the run's lock is free, resuming the run after an expiry, and says whether it was free.
func (e *Engine) writeIfFree(h listening.Handed) (bool, error) {
	lock := e.runs.Of(h.Approval.RunID)
	if !lock.TryLock() {
		return false, nil
	}
	err := e.writeHanded(h)
	lock.Unlock()
	if err == nil && h.Nudge == "" {
		e.resume(h.Approval.RunID)
	}
	return true, err
}

// retrySettle tries each sweep second for what neither a free lock nor a listening drive took, as in the moment a
// child of a parallel group pauses. On shutdown the drive lets go of the lock, and it is written then.
func (e *Engine) retrySettle(ctx context.Context, h listening.Handed) {
	for e.options.Clock.Sleep(ctx, expirySweep) == nil {
		if took, err := e.writeIfFree(h); took {
			e.logSettle(h, err)
			return
		}
		if e.board.HandOff(h) {
			return
		}
	}
	unlock := e.runs.Lock(h.Approval.RunID)
	err := e.writeHanded(h)
	unlock()
	e.logSettle(h, err)
}

func (e *Engine) logSettle(h listening.Handed, err error) {
	if err != nil {
		e.options.Logger.Error("an expiry or a nudge could not be written", slog.String("runId", h.Approval.RunID),
			slog.String("approvalId", h.Approval.ID), slog.String("nudge", h.Nudge), slog.Any("error", err))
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

func expiredValue(a at, approval store.Approval) map[string]any {
	answered := make([]any, 0, len(approval.Answers))
	for _, answer := range approval.Answers {
		answered = append(answered, answer.By)
	}
	return map[string]any{
		keyApproval: approval.ID, keyStep: ref(a), keyExpiresAt: approval.ExpiresAt.UnixMilli(),
		keyReason: expiryReason(a), "answeredBy": answered, "waitingFor": listening.WaitingFor(approval),
	}
}

func expiryReason(a at) string {
	if a.step.Otherwise != nil && a.step.Otherwise.Reason != "" {
		return a.step.Otherwise.Reason
	}
	return "no answer within " + a.step.Within.Text
}

// timedOut ends an approval nobody finished in time. The channel the agent names for failures hears why it stopped.
func (r *runner) timedOut(a at) store.StepResult {
	reason := expiryReason(a)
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
	l := r.e.board.Listen(r.run.ID, child.path)
	work.Done()
	for {
		select {
		case h := <-l.Handed:
			if h.Nudge == "" {
				r.e.board.Unlisten(l)
				return r.expiredUnder(ctx, child, h)
			}
			r.noteHanded(h)
			continue
		case <-work.Ended:
		case <-ctx.Done():
		}
		r.e.board.Unlisten(l)
		return r.drained(ctx, child, outcome, l)
	}
}

// drained writes what was handed to a child as it stopped listening.
func (r *runner) drained(ctx context.Context, child at, outcome flow, l *listening.Listener) flow {
	for {
		select {
		case h := <-l.Handed:
			if h.Nudge == "" {
				return r.expiredUnder(ctx, child, h)
			}
			r.noteHanded(h)
		default:
			return outcome
		}
	}
}

func (r *runner) expiredUnder(ctx context.Context, child at, h listening.Handed) flow {
	r.noteHanded(h)
	return r.runStep(ctx, child)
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
	r.custom(a, events.NameApprovalExpired, expiredValue(a, h.Approval))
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
