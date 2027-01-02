package control

import (
	"log/slog"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/engine/slowtool"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// Run is one run under its lock as a control moves it: its record, its saved steps, and what the engine does to it.
type Run interface {
	// Record gives the run's record, which a move changes in place.
	Record() *store.Run
	// Saved gives the run's saved step results.
	Saved() []store.StepResult
	// Applied records the control.applied event on the run's stream.
	Applied(value map[string]any)
	// End ends the run as stopped with a reason.
	End(reason string)
	// SetStatus saves the run at a status.
	SetStatus(status string)
	// Thawed takes the steps a release moved on.
	Thawed(thawed Thawed)
}

// Closer is what a move needs of the store: closing a stopped run's approvals and moving a released run's deadlines.
type Closer interface {
	Shifter
	CloseApproval(id string) (store.Approval, bool, error)
}

// Acting moves runs as a control rules, with the store, the clock, and what arms the wakes of a released run.
type Acting struct {
	Store Closer
	Now   func() time.Time
	Arm   func(owner slog.Attr, found ...wakes.Wake)
}

// Moved is what a control did to one run, and what is left for after its lock is let go.
type Moved struct {
	RunID    string
	Step     string
	Status   string
	Answered bool
	Err      error
}

// Checkpoint stops or holds a running run at its checkpoint, between steps, and tells whether it is held. A stopped
// or held run's record carries the reason.
func (a Acting) Checkpoint(run Run, verdict seams.Verdict) bool {
	record, now := run.Record(), a.Now()
	run.Applied(Event(verdict, now))
	if verdict.Outcome == seams.OutcomeHold {
		record.HeldFrom, record.HeldAt, record.Reason = store.RunRunning, now, Reason(verdict)
		return true
	}
	record.Reason = Reason(verdict)
	return false
}

// Move brings one waiting, parked, queued or held run in line with a verdict, as Step rules for its status.
func (a Acting) Move(run Run, verdict seams.Verdict) Moved {
	record, now := run.Record(), a.Now()
	step := Step(record.Status, verdict)
	var err error
	switch step {
	case StepEnd:
		run.Applied(Event(verdict, now))
		record.Reason = Reason(verdict)
		run.End(record.Reason)
		err = Close(a.Store, record.ID)
	case StepHold:
		run.Applied(Event(verdict, now))
		record.HeldFrom, record.HeldAt, record.Reason = record.Status, now, Reason(verdict)
		run.SetStatus(store.RunHeld)
	case StepRelease, StepStart:
		var thawed Thawed
		thawed, err = Thaw(a.Store, *record, run.Saved(), HeldFor(*record, now))
		run.Thawed(thawed)
		a.Arm(slog.String("runId", record.ID), Wakes(*record, thawed)...)
		back := Back(record.HeldFrom)
		record.HeldFrom, record.HeldAt, record.Reason = "", time.Time{}, ""
		run.SetStatus(back)
	}
	return Moved{RunID: record.ID, Step: step, Status: record.Status, Answered: Answered(run.Saved()), Err: err}
}

// Loader reads a saved run.
type Loader interface {
	LoadRun(runID string) (store.Run, []store.StepResult, error)
}

// Kept gives the move again, and whether the run moved and its new status was saved. A write that failed may be another
// one, such as an event, so the saved record then says it.
func (m Moved) Kept(runs Loader, failed func() error) (Moved, bool) {
	if m.Step == "" || failed() == nil {
		return m, m.Step != ""
	}
	run, _, err := runs.LoadRun(m.RunID)
	return m, err == nil && run.Status == m.Status
}

// GoOn drives a run a control started or released, or gives a waiting one its kept answers, once its lock is let go.
func (m Moved) GoOn(resume func(runID string), redeliver func(runID string) error) error {
	woken := m.Step == StepRelease || m.Step == StepStart
	answerable := m.Step == StepRelease || m.Step == StepGive
	if woken && m.Status == store.RunRunning || m.Answered && answerable {
		resume(m.RunID)
		return nil
	}
	if answerable {
		return redeliver(m.RunID)
	}
	return nil
}

// Wakes gives the wakes a released run arms again: those of its pending approvals and its waiting steps' tickets.
func Wakes(run store.Run, thawed Thawed) []wakes.Wake {
	found := slowtool.TicketWakes(run.ID, thawed.Steps)
	for _, approval := range thawed.Approvals {
		found = append(found, wakes.ForApproval(approval)...)
	}
	return found
}
