package engine

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/control"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

const (
	keyExpiresAt  = "expiresAt"
	expirySweep   = time.Second
	deadlineShape = "2 January 2006 15:04 UTC"
	handedRoom    = 3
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
	for _, approval := range pending {
		if !control.Held(e.options.Store, approval.RunID) {
			found = append(found, e.nudge(approval.ID, now), e.expire(approval.ID, now))
		}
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

// handed is what the store has settled for a run's drive to write: an expiry when nudge is empty, otherwise the
// reminder or the escalation it names.
type handed struct {
	approval store.Approval
	nudge    string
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
	return e.settle(handed{approval: approval})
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
		found = append(found, e.settle(handed{approval: approval, nudge: kind}))
	}
	return errors.Join(found...)
}

// settle writes what the store settled under a free lock, hands it to the busy drive, or retries it each second.
func (e *Engine) settle(h handed) error {
	if took, err := e.writeIfFree(h); took {
		return err
	}
	if !e.handOff(h) {
		e.spawn(func(ctx context.Context) { e.retrySettle(ctx, h) })
	}
	return nil
}

// writeIfFree writes it when the run's lock is free, resuming the run after an expiry, and says whether it was free.
func (e *Engine) writeIfFree(h handed) (bool, error) {
	lock := e.runs.Of(h.approval.RunID)
	if !lock.TryLock() {
		return false, nil
	}
	err := e.writeHanded(h)
	lock.Unlock()
	if err == nil && h.nudge == "" {
		e.resume(h.approval.RunID)
	}
	return true, err
}

// retrySettle tries each sweep second for what neither a free lock nor a listening drive took, as in the moment a
// child of a parallel group pauses. On shutdown the drive lets go of the lock, and it is written then.
func (e *Engine) retrySettle(ctx context.Context, h handed) {
	for e.options.Clock.Sleep(ctx, expirySweep) == nil {
		if took, err := e.writeIfFree(h); took {
			e.logSettle(h, err)
			return
		}
		if e.handOff(h) {
			return
		}
	}
	unlock := e.runs.Lock(h.approval.RunID)
	err := e.writeHanded(h)
	unlock()
	e.logSettle(h, err)
}

func (e *Engine) logSettle(h handed, err error) {
	if err != nil {
		e.options.Logger.Error("an expiry or a nudge could not be written", slog.String("runId", h.approval.RunID),
			slog.String("approvalId", h.approval.ID), slog.String("nudge", h.nudge), slog.Any("error", err))
	}
}

func (e *Engine) writeHanded(h handed) error {
	r, err := e.load(h.approval.RunID)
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
		keyReason: expiryReason(a), "answeredBy": answered, "waitingFor": waitingFor(approval),
	}
}

func waitingFor(approval store.Approval) []any {
	took := []string{}
	for _, answer := range approval.Answers {
		took = append(took, answer.Slot)
	}
	waiting := []any{}
	for _, slot := range approval.Approvers {
		if !slices.Contains(took, slot) {
			waiting = append(waiting, slot)
		}
	}
	return waiting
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

// listener is a paused child of a parallel group whose siblings still hold the run's drive. An expiry or a nudge of an
// approval under it is handed to it, so the drive that holds the lock writes it itself.
type listener struct {
	runID  string
	prefix string
	handed chan handed
}

func (l *listener) holds(approval store.Approval) bool {
	return approval.RunID == l.runID && (approval.Path == l.prefix || strings.HasPrefix(approval.Path, l.prefix+"."))
}

func (e *Engine) listen(runID, prefix string) *listener {
	l := &listener{runID: runID, prefix: prefix, handed: make(chan handed, handedRoom)}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.listeners[l] = struct{}{}
	return l
}

func (e *Engine) unlisten(l *listener) {
	e.mu.Lock()
	defer e.mu.Unlock()
	delete(e.listeners, l)
}

// handOff gives what the store settled to the busy drive of its run, and says whether one took it.
func (e *Engine) handOff(h handed) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	for l := range e.listeners {
		if !l.holds(h.approval) {
			continue
		}
		select {
		case l.handed <- h:
			return true
		default:
		}
	}
	return false
}

// siblings counts the children of a parallel group still at work. A child paused for a person no longer counts.
type siblings struct {
	left  atomic.Int64
	ended chan struct{}
}

func newSiblings(count int) *siblings {
	s := &siblings{ended: make(chan struct{})}
	s.left.Store(int64(count))
	return s
}

func (s *siblings) done() {
	if s.left.Add(-1) == 0 {
		close(s.ended)
	}
}

// untilSiblingsEnd keeps a child paused for a person listening while its siblings work. What is handed to it is
// written here, under the drive's own lock: a nudge and it listens on, an expiry and the child runs again from its
// saved results, which stops it.
func (r *runner) untilSiblingsEnd(ctx context.Context, child at, outcome flow, work *siblings) flow {
	if outcome.kind != flowPause || outcome.status != store.RunWaiting {
		work.done()
		return outcome
	}
	l := r.e.listen(r.run.ID, child.path)
	work.done()
	for {
		select {
		case h := <-l.handed:
			if h.nudge == "" {
				r.e.unlisten(l)
				return r.expiredUnder(ctx, child, h)
			}
			r.noteHanded(h)
			continue
		case <-work.ended:
		case <-ctx.Done():
		}
		r.e.unlisten(l)
		return r.drained(ctx, child, outcome, l)
	}
}

// drained writes what was handed to a child as it stopped listening.
func (r *runner) drained(ctx context.Context, child at, outcome flow, l *listener) flow {
	for {
		select {
		case h := <-l.handed:
			if h.nudge == "" {
				return r.expiredUnder(ctx, child, h)
			}
			r.noteHanded(h)
		default:
			return outcome
		}
	}
}

func (r *runner) expiredUnder(ctx context.Context, child at, h handed) flow {
	r.noteHanded(h)
	return r.runStep(ctx, child)
}

// noteHanded writes the one event of what the store settled. An expiry is saved on its step for the drive to stop on; a
// reminder or an escalation tells the approval's own channels. A step the run does not hold fails the run.
func (r *runner) noteHanded(h handed) {
	saved, found := r.result(h.approval.Path)
	if !found {
		r.fail(fmt.Errorf("run %s has no step at %s: %w", h.approval.RunID, h.approval.Path, store.ErrNotFound))
		return
	}
	a := r.atPath(h.approval.Path, saved)
	if h.nudge != "" {
		r.noteNudge(a, h)
		return
	}
	r.custom(a, events.NameApprovalExpired, expiredValue(a, h.approval))
	r.tellCards(a, NoteExpired, h.approval)
	saved.Answered = &h.approval
	r.save(h.approval.Path, saved)
}

// noteNudge writes approval.reminded or approval.escalated and tells the approval's channels. Escalation names
// escalateTo and makes nobody an approver. An approval answered while its nudge waited for the lock gets none.
func (r *runner) noteNudge(a at, h handed) {
	if current, err := r.e.options.Store.Approval(h.approval.ID); err != nil || current.Status != store.ApprovalPending {
		return
	}
	name, words, note := events.NameApprovalReminded, "Reminder: ", NoteReminded
	value := map[string]any{keyApproval: h.approval.ID, keyStep: ref(a), "waitingFor": waitingFor(h.approval)}
	if h.nudge == store.NudgeEscalate {
		escalateTo := append([]string{}, a.step.EscalateTo...)
		name, words, note = events.NameApprovalEscalated, "Escalated to "+strings.Join(escalateTo, ", ")+": ", NoteEscalated
		value["escalateTo"] = escalateTo
	}
	r.custom(a, name, value)
	r.tellChannels(a, r.outboxOnly(a.step.Via), words+approvalText(a)+deadlineWords(h.approval))
	r.tellCards(a, note, h.approval)
}
