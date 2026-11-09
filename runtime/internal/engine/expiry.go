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

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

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

// ExpireDue stops every run whose approval is past its deadline.
func (e *Engine) ExpireDue() error {
	pending, err := e.options.Store.PendingApprovals()
	if err != nil {
		return fmt.Errorf("listing the approvals: %w", err)
	}
	now := e.options.Clock.Now()
	found := []error{}
	for _, approval := range pending {
		found = append(found, e.expire(approval.ID, now))
	}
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
	if took, err := e.writeIfFree(approval); took {
		return err
	}
	if !e.handOff(approval) {
		e.spawn(func(ctx context.Context) { e.retryExpiry(ctx, approval) })
	}
	return nil
}

// writeIfFree writes the expiry and resumes the run when its lock is free, and says whether it was.
func (e *Engine) writeIfFree(approval store.Approval) (bool, error) {
	lock := e.runLock(approval.RunID)
	if !lock.TryLock() {
		return false, nil
	}
	err := e.writeExpiry(approval)
	lock.Unlock()
	if err == nil {
		e.resume(approval.RunID)
	}
	return true, err
}

// retryExpiry tries each sweep second for an expiry neither a free lock nor a listening drive took, as in the moment a
// child of a parallel group pauses. On shutdown the drive lets go of the lock, and the expiry is written then.
func (e *Engine) retryExpiry(ctx context.Context, approval store.Approval) {
	for e.options.Clock.Sleep(ctx, expirySweep) == nil {
		if took, err := e.writeIfFree(approval); took {
			e.logExpiry(approval, err)
			return
		}
		if e.handOff(approval) {
			return
		}
	}
	unlock := e.lockRun(approval.RunID)
	err := e.writeExpiry(approval)
	unlock()
	e.logExpiry(approval, err)
}

func (e *Engine) logExpiry(approval store.Approval, err error) {
	if err != nil {
		e.options.Logger.Error("an expiry could not be written",
			slog.String("runId", approval.RunID), slog.String("approvalId", approval.ID), slog.Any("error", err))
	}
}

func (e *Engine) writeExpiry(approval store.Approval) error {
	r, err := e.load(approval.RunID)
	if err != nil {
		return err
	}
	if finalStatus(r.run.Status) {
		return nil
	}
	saved, found := r.result(approval.Path)
	if !found {
		return fmt.Errorf("run %s has no step at %s: %w", approval.RunID, approval.Path, store.ErrNotFound)
	}
	a := r.atPath(approval.Path, saved)
	r.custom(a, events.NameApprovalExpired, expiredValue(a, approval))
	saved.Answered = &approval
	r.save(approval.Path, saved)
	return r.failed()
}

func expiredValue(a at, approval store.Approval) map[string]any {
	answered := make([]any, 0, len(approval.Answers))
	took := []string{}
	for _, answer := range approval.Answers {
		answered = append(answered, answer.By)
		took = append(took, answer.Slot)
	}
	waiting := []any{}
	for _, slot := range approval.Approvers {
		if !slices.Contains(took, slot) {
			waiting = append(waiting, slot)
		}
	}
	return map[string]any{
		keyApproval: approval.ID, keyStep: ref(a), keyExpiresAt: approval.ExpiresAt.UnixMilli(),
		keyReason: expiryReason(a), "answeredBy": answered, "waitingFor": waiting,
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

// listener is a paused child of a parallel group whose siblings still hold the run's drive. An approval under it that
// expires meanwhile is handed to it, so the drive that holds the lock stops the run itself.
type listener struct {
	runID  string
	prefix string
	expiry chan store.Approval
}

func (l *listener) holds(approval store.Approval) bool {
	return approval.RunID == l.runID && (approval.Path == l.prefix || strings.HasPrefix(approval.Path, l.prefix+"."))
}

func (e *Engine) listen(runID, prefix string) *listener {
	l := &listener{runID: runID, prefix: prefix, expiry: make(chan store.Approval, 1)}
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

// handOff gives an expired approval to the busy drive of its run, and says whether one took it.
func (e *Engine) handOff(approval store.Approval) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	for l := range e.listeners {
		if !l.holds(approval) {
			continue
		}
		select {
		case l.expiry <- approval:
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

// untilSiblingsEnd keeps a child paused for a person listening while its siblings work. An expiry handed to it is
// written here, under the drive's own lock, and the child runs again from its saved results, which stops it.
func (r *runner) untilSiblingsEnd(ctx context.Context, child at, outcome flow, work *siblings) flow {
	if outcome.kind != flowPause || outcome.status != store.RunWaiting {
		work.done()
		return outcome
	}
	l := r.e.listen(r.run.ID, child.path)
	work.done()
	select {
	case approval := <-l.expiry:
		r.e.unlisten(l)
		return r.expiredUnder(ctx, child, approval)
	case <-work.ended:
	case <-ctx.Done():
	}
	r.e.unlisten(l)
	select {
	case approval := <-l.expiry:
		return r.expiredUnder(ctx, child, approval)
	default:
		return outcome
	}
}

func (r *runner) expiredUnder(ctx context.Context, child at, approval store.Approval) flow {
	r.noteExpiry(approval)
	return r.runStep(ctx, child)
}

// noteExpiry writes the one approval.expired of an approval and saves it on its step, for the drive to stop on. A
// step the run does not hold fails the run, as writeExpiry does.
func (r *runner) noteExpiry(approval store.Approval) {
	saved, found := r.result(approval.Path)
	if !found {
		r.fail(fmt.Errorf("run %s has no step at %s: %w", approval.RunID, approval.Path, store.ErrNotFound))
		return
	}
	a := r.atPath(approval.Path, saved)
	r.custom(a, events.NameApprovalExpired, expiredValue(a, approval))
	saved.Answered = &approval
	r.save(approval.Path, saved)
}
