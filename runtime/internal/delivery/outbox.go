package delivery

import (
	"context"
	"log/slog"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// Outbox is the store decorator of the outbox on the run record. On the UpdateRun that moves a run with a delivery to a
// final status it arms deliver-<run>-1 first, then writes the delivery pending in that same update, so the end and the
// outbox land together and a crash between the two leaves the run unended and the wake a no-op. When the wake cannot be
// armed after every attempt the delivery is written failed with the schedule sentence, never pending with no wake.
// With inline sending on and time left in the invocation, the wake is armed one lease later and attempt 1 is sent at
// once after the write, the wake standing by for an inline attempt that fails or is interrupted.
type Outbox struct {
	store.Store
	arming wakes.Arming
	now    func() time.Time
	inline *Handler
	end    time.Time
}

// Ended says whether a run status is one a run never leaves, every one of which delivers: completed, stopped (a
// cancelled run) and failed (an expired one too).
func Ended(status string) bool {
	return status == store.RunCompleted || status == store.RunStopped || status == store.RunFailed
}

// UpdateRun writes the run, arming its first delivery when this update ends it. A delivery the store already holds
// past its start is kept as stored, so a late write from a copy of the run never resets an attempt.
func (o *Outbox) UpdateRun(run store.Run) error {
	if run.Delivery == nil || !Ended(run.Status) {
		return o.Store.UpdateRun(run)
	}
	written := run
	if kept, found := o.kept(run.ID); found {
		written.Delivery = &kept
		return o.Store.UpdateRun(written)
	}
	now := o.now()
	inline := o.inlineDue(now)
	at := now
	if inline {
		at = now.Add(leaseFor)
	}
	pending := o.armFirst(run.ID, *run.Delivery, at)
	written.Delivery = &pending
	if err := o.Store.UpdateRun(written); err != nil {
		return err
	}
	if inline && pending.State == store.DeliveryPending {
		o.inline.Inline(context.Background(), run.ID, at)
	}
	return nil
}

// armFirst arms deliver-<run>-1 at the time given and gives the delivery pending at attempt 1, or failed with the
// schedule sentence when the wake cannot be armed.
func (o *Outbox) armFirst(runID string, pending store.Delivery, at time.Time) store.Delivery {
	pending.State, pending.Attempts, pending.NextAt, pending.LastFailure = store.DeliveryPending, 1, at.UTC(), ""
	if err := o.arming.ArmOne(context.Background(), wakes.DeliveryWake(runID, 1, at)); err != nil {
		o.arming.Logger.LogAttrs(context.Background(), slog.LevelError, "delivery not scheduled",
			slog.String("runId", runID), slog.String("address", pending.Address), slog.String("error", err.Error()))
		pending.State, pending.NextAt = store.DeliveryFailed, time.Time{}
		pending.LastFailure = Sentence(pending.Address, stop(ClassSchedule))
	}
	return pending
}

// kept gives the delivery the store holds for a run when it has already started, pending, sent or failed.
func (o *Outbox) kept(runID string) (store.Delivery, bool) {
	stored, _, err := o.LoadRun(runID)
	if err != nil || stored.Delivery == nil || stored.Delivery.State == "" {
		return store.Delivery{}, false
	}
	return *stored.Delivery, true
}
