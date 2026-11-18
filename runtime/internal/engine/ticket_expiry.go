package engine

import (
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/slowtool"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// keyEvent names the event a wait ended on.
const keyEvent = "event"

// ticketDeadline is the earliest deadline of the run's steps that wait on a ticket, kept on the run while it waits so
// the sweep finds a passed one without reading every run's steps; zero once the run no longer waits.
func (r *runner) ticketDeadline(status string) time.Time {
	if status != store.RunWaiting {
		return time.Time{}
	}
	return slowtool.Earliest(r.savedSteps())
}

func (r *runner) savedSteps() []store.StepResult {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Collect(maps.Values(r.saved))
}

// armWaits arms a one-time sweep wake at the deadline of each step of the paused run that waits on a ticket, and the
// wake that stops it when it parked at its budget.
func (r *runner) armWaits() {
	r.e.arm(slog.String("runId", r.run.ID), slowtool.TicketWakes(r.run.ID, r.savedSteps())...)
	r.armParked()
}

// firstSweep tells whether this is the engine's first sweep, the one that also takes the waiting runs parked before
// runs kept a ticket deadline.
func (e *Engine) firstSweep() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	first := !e.swept
	e.swept = true
	return first
}

func (e *Engine) sweepAgain() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.swept = false
}

// expireTickets is the sweep's turn at a waiting run whose ticket deadline passed, or whose deadline is not known yet
// as it parked before runs kept one. Under the run's lock it reloads the run and fails each step whose deadline passed
// with no answer kept for its attempt, then resumes the run so its failure handling decides; a run with none due only
// has its deadline written. A run this process is busy with is left to a later sweep, which then takes the runs with
// no deadline written again.
func (e *Engine) expireTickets(runID string, now time.Time) error {
	if busy := e.runs.Of(runID); busy.TryLock() {
		busy.Unlock()
	} else {
		e.sweepAgain()
		return nil
	}
	defer e.lockRun(runID)()
	r, err := e.load(runID)
	if err != nil || r.run.Status != store.RunWaiting {
		return err
	}
	answers, err := e.options.Store.TicketAnswers(runID)
	if err != nil {
		return fmt.Errorf("reading the ticket answers of run %s: %w", runID, err)
	}
	due := slowtool.Due(r.savedSteps(), answers, now)
	for _, res := range due {
		a := r.atPath(res.Path, res)
		r.custom(a, events.NameWaitEnded, map[string]any{keyStep: refAt(a, res.Attempt), keyEvent: res.Awaiting})
		r.complete(a, slowtool.Expire(a.step, res))
	}
	if len(due) == 0 {
		if deadline := r.ticketDeadline(store.RunWaiting); !deadline.Equal(r.run.Deadline) {
			r.setStatus(store.RunWaiting)
		}
		return r.failed()
	}
	if err := r.failed(); err != nil {
		return err
	}
	e.resume(runID)
	return nil
}

// dueTickets tells whether the sweep takes a waiting run for its tickets: its deadline passed, or, on this engine's
// first sweep, it has none written, as a run parked before runs kept one.
func dueTickets(run store.Run, now time.Time, first bool) bool {
	return run.Reason != store.ReasonBudget && (slowtool.Passed(run, now) || first && run.Deadline.IsZero())
}
