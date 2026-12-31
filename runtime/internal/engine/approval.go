package engine

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/bind"
	"github.com/baori-ai/baori/runtime/internal/engine/approved"
	"github.com/baori-ai/baori/runtime/internal/engine/cards"
	"github.com/baori-ai/baori/runtime/internal/engine/control"
	"github.com/baori-ai/baori/runtime/internal/engine/expiry"
	"github.com/baori-ai/baori/runtime/internal/engine/handover"
	"github.com/baori-ai/baori/runtime/internal/engine/listening"
	"github.com/baori-ai/baori/runtime/internal/engine/outbox"
	"github.com/baori-ai/baori/runtime/internal/engine/planpath"
	"github.com/baori-ai/baori/runtime/internal/engine/scope"
	"github.com/baori-ai/baori/runtime/internal/engine/slowtool"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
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
	r.tellChannels(a, r.outboxOnly(a.step.Via), approved.RequestText(a.step, approval, read.failed))
	r.tellCards(a, NoteRequested, approval)
	return store.StepResult{Status: events.StatusWaiting, Attempt: 1, Binding: binding}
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
		Write: e.writeHanded, Resume: e.resume, Spawn: e.spawn, Lapsed: e.resumeLapsed, Pace: e.resumedAt,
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
		return []error{e.stopUnanswered(now), e.options.Memory.Sweep(context.Background(), now), e.Effects().Sweep()}
	})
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

// approvalsOf gives the approvals with an operation id for a write path. A skip's record has none: the id is minted at
// the send, so a skip disturbs no id of the stream.
func (r *runner) approvalsOf(path string) []store.StepResult {
	r.mu.Lock()
	defer r.mu.Unlock()
	return approved.Binding(r.saved, path)
}

// checkApprovals is the execute-time check. A write is held to the approvals that bind it, and a fallback also to those
// of every write it falls back from, for the fields that write has (D-01M6JQ19F2MB7MHMPYA86068XM), and after a skip to
// the line that cleared it. Only a write's own fallback lies under its path, and a group has no approvals, so going up
// the path finds exactly those. A write that names an approval must also be bound by it.
func (w *writer) checkApprovals() error {
	if err := w.boundByTheNamedApproval(); err != nil {
		return err
	}
	if err := w.heldToTheLinesAround(); err != nil {
		return err
	}
	if err := w.heldTo(w.a.path, bind.Check); err != nil {
		return err
	}
	for origin := parentPath(w.a.path); origin != ""; origin = parentPath(origin) {
		if err := w.heldTo(origin, bind.CheckCarried); err != nil {
			return err
		}
		if err := w.refusedAfterASkip(origin); err != nil {
			return err
		}
	}
	return nil
}

// boundByTheNamedApproval holds a write to the approval it names: one by that id must bind the write or a write it
// falls back from. Whether that approval has been answered is for heldTo to say.
func (w *writer) boundByTheNamedApproval() error {
	named := w.a.step.Approval
	if named == "" || planpath.NamesItsApproval(w.r.top, w.a.path, named) {
		return nil
	}
	return fmt.Errorf("step %s names the approval %s, and no approval by that id binds it", w.a.path, named)
}

// heldTo walks the plan rather than the saved results, so an approval that failed or never ran still counts: each one
// that binds the write path must have a finished answer or a recorded skip, and the input must be what that holds.
func (w *writer) heldTo(writePath string, check func(map[string]any, any) error) error {
	return approved.HeldTo(w.r.approvalsBinding(writePath), w.r.result, w.a.input, check)
}

// tellCards tells the approval channels of a note, with the approval as the store holds it now. They show it away
// from the run's lock, and cards.Recorder writes notify.sent for each card they report while the approval is pending.
func (r *runner) tellCards(a at, kind string, given store.Approval) {
	if r.e.options.Channels == nil {
		return
	}
	approval := given
	if current, err := r.e.options.Store.Approval(given.ID); err == nil {
		approval = current
	}
	note := ChannelNote{
		Kind: kind, Approval: approval, Agent: r.top.Agent, Title: approvalText(a), Risk: r.top.Risk, Via: a.step.Via,
	}
	shown := cards.Shown{
		RunID: r.run.ID, Step: ref(a), Trace: r.stepTrace(a), ApprovalID: approval.ID,
		Settled: approval.Status != store.ApprovalPending,
	}
	r.e.options.Channels.Send(note, func(sent []CardSent) { r.e.cardRecorder().Record(shown, sent) })
}

// cardRecorder is the engine as a channel's reports of the cards it showed reach it.
func (e *Engine) cardRecorder() cards.Recorder {
	o := e.options
	return cards.Recorder{Store: o.Store, Lock: e.runs.Lock, Now: o.Clock.Now, Logger: o.Logger, Hub: o.Hub}
}

// tellChannels writes one outbox message per channel and emits notify.sent for each.
func (r *runner) tellChannels(a at, via map[string]any, text string) []any {
	sent := make([]any, 0, len(via))
	for _, channel := range r.saveOutbox(via, a.path, text) {
		to, _ := via[channel].(string)
		r.custom(a, events.NameNotifySent, map[string]any{
			keyStep: ref(a), "channel": channel, "to": to, "preview": text, "outbox": true,
		})
		sent = append(sent, channel)
	}
	return sent
}

// outboxOnly leaves out of an approval's via the keys that name an approval channel's connection: those show a card
// there instead, so they are no outbox target.
func (r *runner) outboxOnly(via map[string]any) map[string]any {
	if r.e.options.Channels == nil {
		return via
	}
	return handover.OutboxOnly(via, r.e.options.Channels.Holds)
}

func (r *runner) saveOutbox(via map[string]any, path, text string) []string {
	message := store.Message{RunID: r.run.ID, Path: path, Text: text}
	return outbox.Save(r.e.options.Store.SaveOutbox, r.e.options.Clock.Now, message, via, func(err error) {
		r.fail(fmt.Errorf("writing to the outbox: %w", err))
	})
}

// KeepTo keeps the engine off every run another version of the guard started, whichever way it is asked to drive one.
// Call it before ResumeLapsed.
func (e *Engine) KeepTo(foreign func(run store.Run) bool) { e.foreign.Store(&foreign) }

// anothers says whether another version of the guard started the run, and tells the log a drive of it was refused.
func (e *Engine) anothers(run store.Run) bool {
	foreign := e.foreign.Load()
	if foreign == nil || !(*foreign)(run) {
		return false
	}
	e.options.Logger.Error("a run of another version is not driven here, the next sweep hands it over",
		slog.String("runId", run.ID), slog.String("version", run.FunctionVersion))
	return true
}

// resumeAnswered goes on with each waiting run whose approval has its answer. An answer is saved before the run goes
// on, so a guard that dies or cannot reach its store between the two leaves the run waiting with nothing to wait for.
// Under a control that keeps answers it does nothing. One run that cannot be read is told, and the pass goes on.
func (e *Engine) resumeAnswered() error {
	if e.control.Keeps() {
		return nil
	}
	found := []error{}
	for after := int64(0); ; {
		page, last, err := e.options.Store.AnsweredApprovals(e.options.Clock.Now(), after, slowtool.Batch)
		if err != nil {
			return errors.Join(append(found, fmt.Errorf("listing the answered approvals of waiting runs: %w", err))...)
		}
		for _, approval := range page {
			found = append(found, e.goOnAnswered(approval))
		}
		if len(page) < slowtool.Batch {
			return errors.Join(found...)
		}
		after = last
	}
}

// goOnAnswered resumes the run of an answered approval when its step still waits, and first writes the answer on the
// step when it never got there. An approval the run went past, or asked again since, changes nothing.
func (e *Engine) goOnAnswered(approval store.Approval) error {
	if e.runs.Busy(approval.RunID) {
		return nil
	}
	run, steps, err := e.options.Store.LoadRun(approval.RunID)
	if err != nil {
		return fmt.Errorf("loading run %s: %w", approval.RunID, err)
	}
	at := stepOf(steps, approval.Path)
	switch {
	case run.Status != store.RunWaiting || at.Status != events.StatusWaiting:
		return nil
	case control.Answered([]store.StepResult{at}):
		e.resume(run.ID)
		return nil
	}
	if asked, err := e.askedAgain(approval); err != nil || asked {
		return err
	}
	if approval.Status == store.ApprovalExpired {
		return e.settler().Settle(listening.Handed{Approval: approval})
	}
	return e.recordAnswer(approval)
}

// resumeLapsed is what the expiry sweep resumes at its slower pace: the running runs whose lease lapsed by now, and the
// waiting ones whose approval is answered.
func (e *Engine) resumeLapsed(now time.Time) error {
	return errors.Join(e.answering().ResumeRunning(now), e.resumeAnswered())
}

func stepOf(steps []store.StepResult, path string) store.StepResult {
	for _, step := range steps {
		if step.Path == path {
			return step
		}
	}
	return store.StepResult{}
}

// askedAgain says whether a newer approval of the same step still waits for its answer.
func (e *Engine) askedAgain(approval store.Approval) (bool, error) {
	pending, err := e.options.Store.PendingApprovals()
	if err != nil {
		return false, fmt.Errorf("listing the pending approvals of run %s: %w", approval.RunID, err)
	}
	for _, one := range pending {
		if one.RunID == approval.RunID && one.Path == approval.Path {
			return true, nil
		}
	}
	return false, nil
}
