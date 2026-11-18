package control

import (
	"errors"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// Batch bounds how many runs one read lists, so a control over many runs goes a page at a time.
const Batch = 100

// Runs is what the engine does to one run under its lock: end it, hold it or wake it, as the verdict and the run's
// status allow. A run in another status is left as it is.
type Runs interface {
	Act(runID string, verdict seams.Verdict) error
}

// Lister lists a page of the runs of a status that no guard process drives, oldest first.
type Lister interface {
	LapsedRuns(status string, now time.Time, after int64, limit int) ([]string, int64, error)
}

// Claim takes a lease of a scope and key once, without waiting, so one guard process at a time does a pass. It says
// whether it took it and gives what lets it go.
type Claim func(scope, key string) (func(), bool)

// Parked brings waiting, parked, queued and held runs in line with the control in force. Claim, when set, keeps two
// processes from starting queued runs at once, so they start in arrival order.
type Parked struct {
	Gate  Gate
	Store Lister
	Runs  Runs
	Now   func() time.Time
	Claim Claim
}

// queueKey is the key of the lease one process holds while it starts the runs queued for later.
const queueKey = "start"

// Enforce acts on every run the parked runs column reaches: Stop cancels waiting, parked and queued runs, Emergency
// stop holds them, and with no control the runs queued for later start and kept answers are given. It is resumable:
// a pass cut short leaves the rest for the next.
func (p Parked) Enforce() error {
	verdict, err := p.Gate.Verdict(seams.ColumnParkedRuns)
	if err != nil {
		return err
	}
	if verdict.Outcome == seams.OutcomeAsToday {
		_, given := p.each(store.RunWaiting, verdict)
		return errors.Join(p.startQueued(verdict), given)
	}
	statuses := map[string][]string{
		seams.OutcomeCancel: {store.RunQueued, store.RunWaiting, store.RunParked},
		seams.OutcomeHold:   {store.RunQueued, store.RunWaiting, store.RunParked},
	}[verdict.Outcome]
	found := []error{}
	for _, status := range statuses {
		_, err := p.each(status, verdict)
		found = append(found, err)
	}
	return errors.Join(found...)
}

// TicketVerdict says what the control in force does to a ticket answer that arrives.
func (p Parked) TicketVerdict() (seams.Verdict, error) {
	return p.Gate.Verdict(seams.ColumnTickets)
}

// Release wakes held runs, the ones named or every one when none is named, and gives how many it reached.
func (p Parked) Release(ids []string, who string) (int, error) {
	return p.held(ids, seams.Verdict{
		Outcome: seams.OutcomeAsToday, Action: store.ControlRelease, Name: "Release",
		Who: who,
	})
}

// Cancel ends held runs as Stop does, the ones named or every one when none is named, and gives how many.
func (p Parked) Cancel(ids []string, who string) (int, error) {
	return p.held(ids, seams.Verdict{
		Outcome: seams.OutcomeCancel, Action: store.ControlCancel, Name: "Cancel",
		Who: who,
	})
}

func (p Parked) held(ids []string, verdict seams.Verdict) (int, error) {
	if len(ids) == 0 {
		return p.each(store.RunHeld, verdict)
	}
	found := []error{}
	for _, id := range ids {
		found = append(found, p.Runs.Act(id, verdict))
	}
	return len(ids), errors.Join(found...)
}

func (p Parked) each(status string, verdict seams.Verdict) (int, error) {
	count, found := 0, []error{}
	for after := int64(0); ; {
		page, last, err := p.Store.LapsedRuns(status, p.Now(), after, Batch)
		if err != nil {
			return count, fmt.Errorf("listing the %s runs: %w", status, err)
		}
		for _, runID := range page {
			found = append(found, p.Runs.Act(runID, verdict))
		}
		count += len(page)
		if len(page) < Batch {
			return count, errors.Join(found...)
		}
		after = last
	}
}

// Step is what one run does under a verdict, by its status: End, Hold, Start (a queued run), Release (a held run),
// Give (a waiting run gets its kept answers) or nothing.
func Step(status string, verdict seams.Verdict) string {
	return map[string]map[string]string{
		seams.OutcomeCancel: {
			store.RunQueued: StepEnd, store.RunWaiting: StepEnd, store.RunParked: StepEnd, store.RunHeld: StepEnd,
		},
		seams.OutcomeHold: {store.RunQueued: StepHold, store.RunWaiting: StepHold, store.RunParked: StepHold},
		seams.OutcomeAsToday: {
			store.RunQueued: StepStart, store.RunHeld: StepRelease, store.RunWaiting: StepGive,
		},
	}[verdict.Outcome][status]
}

// The steps a run takes under a control.
const (
	StepEnd     = "end"
	StepHold    = "hold"
	StepStart   = "start"
	StepRelease = "release"
	StepGive    = "give"
)

// Event gives the value of the control.applied event a run's stream records.
func Event(verdict seams.Verdict, at time.Time) map[string]any {
	value := map[string]any{"action": verdict.Action, "who": verdict.Who, "at": at.UTC().Format(time.RFC3339)}
	if verdict.Reason != "" {
		value["reason"] = verdict.Reason
	}
	return value
}

// Close closes the pending approvals of a run a control ended, so no channel or sweep acts on them again.
func Close(s interface {
	PendingApprovals() ([]store.Approval, error)
	ExpireApproval(id string, at time.Time) (store.Approval, bool, error)
}, runID string, at time.Time,
) error {
	pending, err := s.PendingApprovals()
	if err != nil {
		return fmt.Errorf("listing the pending approvals of run %s: %w", runID, err)
	}
	found := []error{}
	for _, approval := range pending {
		if approval.RunID == runID {
			_, _, err := s.ExpireApproval(approval.ID, latest(at, approval.ExpiresAt))
			found = append(found, err)
		}
	}
	return errors.Join(found...)
}

func latest(at, deadline time.Time) time.Time {
	if deadline.After(at) {
		return deadline
	}
	return at
}

// Back gives the status a released run goes back to: a run held at its checkpoint or while queued runs again, and a
// waiting or parked run waits again.
func Back(heldFrom string) string {
	if heldFrom == store.RunWaiting || heldFrom == store.RunParked {
		return heldFrom
	}
	return store.RunRunning
}

// Sweep finishes what a control left, as a pass cut short by a crash leaves runs the next sweep reaches: the runs Stop
// or Emergency stop has not reached yet, and with no control in force the runs queued for later that Unpause has not
// started, including one queued after its pass listed them.
func (p Parked) Sweep() error {
	verdict, err := p.Gate.Verdict(seams.ColumnParkedRuns)
	switch {
	case err != nil:
		return err
	case verdict.Outcome == seams.OutcomeCancel || verdict.Outcome == seams.OutcomeHold:
		return p.Enforce()
	case verdict.Outcome == seams.OutcomeAsToday:
		return p.startQueued(verdict)
	}
	return nil
}

// startQueued starts the runs queued for later, oldest first, while this process holds the queue's claim; another
// process starting them leaves them to it. A store with no queued run is not claimed.
func (p Parked) startQueued(verdict seams.Verdict) error {
	first, _, err := p.Store.LapsedRuns(store.RunQueued, p.Now(), 0, 1)
	if err != nil || len(first) == 0 {
		return err
	}
	if p.Claim != nil {
		release, took := p.Claim(store.LeaseQueue, queueKey)
		if !took {
			return nil
		}
		defer release()
	}
	_, err = p.each(store.RunQueued, verdict)
	return err
}

// Held tells whether a run is held, so no sweep, deadline or reminder acts on it. A run that cannot be read is not.
func Held(s interface {
	LoadRun(runID string) (store.Run, []store.StepResult, error)
}, runID string,
) bool {
	run, _, err := s.LoadRun(runID)
	return err == nil && run.Status == store.RunHeld
}
