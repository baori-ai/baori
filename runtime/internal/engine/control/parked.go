package control

import (
	"errors"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// Batch bounds how many runs one read lists, so a control over many runs goes a page at a time.
const Batch = 100

// Runs is what the engine does to one run under its lock: end it, hold it or wake it, as the verdict and the run's
// status allow. A run in another status is left as it is. It says whether the run moved and its move was saved.
type Runs interface {
	Act(runID string, verdict seams.Verdict) (bool, error)
}

// Lister lists a page of the runs of a status that no guard process drives, oldest first.
type Lister interface {
	LapsedRuns(status string, now time.Time, after int64, limit int) ([]string, int64, error)
}

// Claim takes a lease of a scope and key once, without waiting, so one guard process at a time does a pass. It says
// whether it took it and gives what lets it go.
type Claim func(scope, key string) (func(), bool)

// Parked brings waiting, parked, queued and held runs in line with the control in force. Claim, when set, keeps two
// processes from starting queued runs at once, so they start in arrival order. Failed, when set, is told of each listed
// run that could not be moved, which is then no error of the pass.
type Parked struct {
	Gate  Gate
	Store Lister
	Runs  Runs
	Now   func() time.Time
	Claim Claim
	// Failed is nil for a control a person applies, who reads what could not be moved.
	Failed func(runID string, err error)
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

// Release wakes held runs, the ones named or every one when none is named, and gives how many it moved.
// A run that is not held when its turn comes is left alone and not counted.
func (p Parked) Release(ids []string, who string) (int, error) {
	return p.held(ids, seams.Verdict{
		Outcome: seams.OutcomeAsToday, Action: store.ControlRelease, Name: "Release",
		Who: who, HeldOnly: true,
	})
}

// Cancel ends held runs as Stop does, the ones named or every one when none is named, and gives how many it
// ended. A run that is not held when its turn comes is left alone and not counted.
func (p Parked) Cancel(ids []string, who string) (int, error) {
	return p.held(ids, seams.Verdict{
		Outcome: seams.OutcomeCancel, Action: store.ControlCancel, Name: "Cancel",
		Who: who, HeldOnly: true,
	})
}

func (p Parked) held(ids []string, verdict seams.Verdict) (int, error) {
	if len(ids) == 0 {
		return p.each(store.RunHeld, verdict)
	}
	count, found := 0, []error{}
	for _, id := range ids {
		moved, err := p.Runs.Act(id, verdict)
		if moved {
			count++
		}
		found = append(found, err)
	}
	return count, errors.Join(found...)
}

// each acts on every run of a status, a page at a time, and gives how many of them moved.
func (p Parked) each(status string, verdict seams.Verdict) (int, error) {
	count, found := 0, []error{}
	for after := int64(0); ; {
		page, last, err := p.Store.LapsedRuns(status, p.Now(), after, Batch)
		if err != nil {
			return count, fmt.Errorf("listing the %s runs: %w", status, err)
		}
		for _, runID := range page {
			moved, err := p.Runs.Act(runID, verdict)
			if moved {
				count++
			}
			found = append(found, p.told(runID, err))
		}
		if len(page) < Batch {
			return count, errors.Join(found...)
		}
		after = last
	}
}

// Telling gives the pass that tells failed of each listed run it could not move, for a caller no person waits for.
func (p Parked) Telling(failed func(runID string, err error)) Parked {
	p.Failed = failed
	return p
}

// told hands what went wrong with one run to Failed, and gives it back when nobody is told.
func (p Parked) told(runID string, err error) error {
	if err == nil || p.Failed == nil {
		return err
	}
	p.Failed(runID, err)
	return nil
}

// Step is what one run does under a verdict, by its status: End, Hold, Start (a queued run), Release (a held run),
// Give (a waiting run gets its kept answers) or nothing. A verdict for held runs only gives nothing to any other run.
func Step(status string, verdict seams.Verdict) string {
	if verdict.HeldOnly && status != store.RunHeld {
		return ""
	}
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

// Close closes every pending approval of a run a control ended, deadline or not, so it leaves the pending list and no
// channel, reminder, escalation or sweep acts on it again.
func Close(s interface {
	PendingApprovals() ([]store.Approval, error)
	CloseApproval(id string) (store.Approval, bool, error)
}, runID string,
) error {
	pending, err := s.PendingApprovals()
	if err != nil {
		return fmt.Errorf("listing the pending approvals of run %s: %w", runID, err)
	}
	found := []error{}
	for _, approval := range pending {
		if approval.RunID == runID {
			_, _, err := s.CloseApproval(approval.ID)
			found = append(found, err)
		}
	}
	return errors.Join(found...)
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

// Due is a pending approval the expiry sweep acts on, and the time its reminders and escalation are due by: now, or
// the zero time for an approval of a run that ended, so no reminder or escalation of it is told.
type Due struct {
	ID      string
	NudgeAt time.Time
}

// Dues gives the pending approvals the expiry sweep acts on: none of a held run, whose deadlines wait for its release,
// and no reminder or escalation of a run that ended. An approval of a run that is gone is acted on as today. One of a
// run that cannot be read is left to the next sweep, as the run may be held.
func Dues(s interface {
	LoadRun(runID string) (store.Run, []store.StepResult, error)
}, pending []store.Approval, now time.Time,
) []Due {
	found := []Due{}
	for _, approval := range pending {
		run, _, err := s.LoadRun(approval.RunID)
		switch {
		case errors.Is(err, store.ErrNotFound):
			found = append(found, Due{ID: approval.ID, NudgeAt: now})
		case err != nil:
		case run.Status == store.RunHeld:
		case stepplan.Final(run.Status):
			found = append(found, Due{ID: approval.ID})
		default:
			found = append(found, Due{ID: approval.ID, NudgeAt: now})
		}
	}
	return found
}
