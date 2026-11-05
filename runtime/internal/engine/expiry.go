package engine

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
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
		found = append(found, e.expireIfFree(approval, now))
	}
	return errors.Join(found...)
}

// expireIfFree stops a run unless its drive holds its lock, as a parallel sibling can for as long as a wait lasts. Such
// a run is left to a later sweep, so one busy run stalls neither the others nor a shutdown. Answers to it stay refused
// meanwhile, since the deadline check is in the store.
func (e *Engine) expireIfFree(approval store.Approval, at time.Time) error {
	lock := e.runLock(approval.RunID)
	if !lock.TryLock() {
		return nil
	}
	moved, err := e.expireHolding(approval.ID, at)
	lock.Unlock()
	if moved {
		e.resume(approval.RunID)
	}
	return err
}

func (e *Engine) expireHolding(approvalID string, at time.Time) (bool, error) {
	approval, moved, err := e.options.Store.ExpireApproval(approvalID, at)
	if err != nil {
		return false, fmt.Errorf("expiring an approval: %w", err)
	}
	if !moved {
		return false, nil
	}
	if err := e.writeExpiry(approval); err != nil {
		return false, err
	}
	return true, nil
}

// refuseLate stops the run a late answer found still open, so the outcome does not wait for the sweep, and hands back
// the refusal. A failure to stop it is logged: the answer is refused whatever happens next.
func (e *Engine) refuseLate(approvalID string, at time.Time, refusal error) error {
	if err := e.expire(approvalID, at); err != nil {
		e.options.Logger.Error("a late answer could not stop its run",
			slog.String("approvalId", approvalID), slog.Any("error", err))
	}
	return refusal
}

func (e *Engine) expire(approvalID string, at time.Time) error {
	approval, moved, err := e.options.Store.ExpireApproval(approvalID, at)
	if err != nil {
		return fmt.Errorf("expiring an approval: %w", err)
	}
	if !moved {
		return nil
	}
	if err := e.recordExpiry(approval); err != nil {
		return err
	}
	e.resume(approval.RunID)
	return nil
}

// recordExpiry writes the one approval.expired of an approval, whichever caller won the store's compare-and-set, and
// hands the approval to the drive that stops the run. A run that already ended has nothing left to stop.
func (e *Engine) recordExpiry(approval store.Approval) error {
	defer e.lockRun(approval.RunID)()
	return e.writeExpiry(approval)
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
