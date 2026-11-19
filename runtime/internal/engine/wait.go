package engine

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/answering"
	"github.com/baori-ai/baori/runtime/internal/engine/callback"
	"github.com/baori-ai/baori/runtime/internal/engine/checkback"
	"github.com/baori-ai/baori/runtime/internal/engine/earlyevent"
	"github.com/baori-ai/baori/runtime/internal/engine/ledger"
	"github.com/baori-ai/baori/runtime/internal/engine/slowtool"
	"github.com/baori-ai/baori/runtime/internal/engine/split"
	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// keyEvent names the event a wait ended on.
const keyEvent = "event"

// runWait sleeps through the clock seam. In fakes mode the wait lasts at most shortenedWait, and the events say so.
func (r *runner) runWait(ctx context.Context, a at) store.StepResult {
	waited, err := stepplan.Wait(a.step, a.path, r.e.options.Clock.Now())
	if err != nil {
		return failureOf(err, 1)
	}
	waited.Value[keyStep] = ref(a)
	if r.waitLength(waited.Length) != waited.Length {
		waited.Value["shortened"] = true
	}
	r.custom(a, events.NameWaitStarted, waited.Value)
	if r.e.options.Mode != ModeFakes && split.Wait(split.Threshold(r.top.ParkThreshold), waited.Length).Split {
		return slowtool.ParkWait(r.run.ID, a.path, r.e.options.Clock.Now().Add(waited.Length), waited.Text)
	}
	if err := r.e.options.Clock.Sleep(ctx, r.waitLength(waited.Length)); err != nil {
		return failureOf(err, 1)
	}
	r.custom(a, events.NameWaitEnded, waited.Value)
	return store.StepResult{Status: events.StatusDone, Attempt: 1, Output: map[string]any{"waited": waited.Text}}
}

// runWaitFor pauses the run. Nothing blocks: the run resumes through the store when Deliver finds it waiting.
// An event addressed to this run that came before the step parked is held, and the step takes it once as it parks.
func (r *runner) runWaitFor(_ context.Context, a at) store.StepResult {
	r.custom(a, events.NameWaitStarted, map[string]any{keyStep: ref(a), "event": a.step.Event})
	taken, found, err := earlyevent.Taken(r.e.options.Store, r.run.ID, a.step.Event, a.step.Source,
		func(payload any) error { return checkAgainst(a.step.Payload, payload) })
	if err != nil {
		return failureOf(err, 1)
	}
	if !found {
		return store.StepResult{Status: events.StatusWaiting, Attempt: 1, Awaiting: a.step.Event}
	}
	r.custom(a, events.NameWaitEnded, map[string]any{keyStep: ref(a), keyEvent: a.step.Event})
	return taken
}

// Delivery is an outside event. An empty RunID offers it to every run waiting for that event.
type Delivery = earlyevent.Delivery

// Delivered is what one delivery did: how many runs took the event, and how many have it queued.
type Delivered = earlyevent.Delivered

// Deliver gives an outside event to the runs waiting for it and resumes each one once. It says how many took it and
// how many have it queued; a second delivery of the same event finds nobody waiting and changes nothing.
func (e *Engine) Deliver(d Delivery) (Delivered, error) {
	got := Delivered{}
	for _, status := range []string{store.RunRunning, store.RunWaiting} {
		runs, err := e.options.Store.Runs(status)
		if err != nil {
			return got, fmt.Errorf("listing %s runs: %w", status, err)
		}
		for _, run := range runs {
			if d.RunID != "" && d.RunID != run.ID {
				continue
			}
			if err := e.deliverTo(run.ID, d, &got); err != nil {
				return got, err
			}
		}
	}
	return got, nil
}

// deliverTo reads the run's saved results without its lock and takes the lock only when a step waits for the event,
// so a delivery never waits behind a run being driven that waits for nothing. When a drive holds the lock, the event
// is counted queued, not taken: the run takes it, and resumes, once the drive lets it go and only if a step still
// waits for it.
func (e *Engine) deliverTo(runID string, d Delivery, got *Delivered) error {
	seen, err := e.load(runID)
	if err != nil {
		return err
	}
	a, _, found := seen.awaiting(d)
	if !found {
		return e.holdEarly(runID, d)
	}
	if err := checkAgainst(a.step.Payload, d.Payload); err != nil {
		return err
	}
	took, failed := false, error(nil)
	now := e.runs.After(runID, func(later bool) {
		took, failed = e.deliverLocked(runID, d)
		if took && failed == nil {
			e.resume(runID)
		}
		if later {
			e.failedLater(runID, "an event could not be given to its run", failed)
		}
	})
	if !now {
		got.Queued++
		return nil
	}
	if took && failed == nil {
		got.Taken++
	}
	return failed
}

// holdEarly keeps an event no step waits for yet, and gives it at once to a step that parked for it as it was held.
func (e *Engine) holdEarly(runID string, d Delivery) error {
	early := earlyevent.Early{
		RunID: d.RunID, Event: d.Event, Source: d.Source, Payload: d.Payload, At: e.options.Clock.Now(),
		Again: d.Took != nil,
	}
	if held, err := earlyevent.Hold(e.options.Store, early); !held || !e.parkedFor(runID, d) {
		return err
	}
	e.runs.After(runID, func(bool) {
		e.failedLater(runID, "a held early event could not be given to its run", e.giveHeld(early))
	})
	return nil
}

func (e *Engine) deliverLocked(runID string, d Delivery) (bool, error) {
	r, err := e.load(runID)
	if err != nil {
		return false, err
	}
	a, res, found := r.awaiting(d)
	if !found || r.run.Status == store.RunHeld {
		return false, nil
	}
	if err := checkAgainst(a.step.Payload, d.Payload); err != nil {
		return false, err
	}
	r.custom(a, events.NameWaitEnded, map[string]any{keyStep: ref(a), "event": d.Event})
	done := res
	done.Status, done.Output, done.Awaiting, done.Took = events.StatusDone, d.Payload, "", d.Took
	r.complete(a, callback.Done(res, done, modelHost{r: r, a: a}))
	return true, r.failed()
}

// parkedFor reads the run again, after an early event was held, and says whether a step parked for it meanwhile.
func (e *Engine) parkedFor(runID string, d Delivery) bool {
	now, err := e.load(runID)
	return err == nil && len(earlyevent.Awaiting(now.saved, d.Event)) > 0
}

// giveHeld gives an early event just held to the step that parked as it was held, under the run's lock, so it never
// waits for the next start or wake; the drive then goes on.
func (e *Engine) giveHeld(early earlyevent.Early) error {
	return earlyevent.GiveHeld(e.options.Store, early, func(took *store.Took, payload any) error {
		d := Delivery{Event: early.Event, Source: early.Source, RunID: early.RunID, Payload: payload, Took: took}
		given, err := e.deliverLocked(early.RunID, d)
		if given && err == nil {
			e.resume(early.RunID)
		}
		return err
	})
}

func (r *runner) awaiting(d Delivery) (at, store.StepResult, bool) {
	for _, path := range earlyevent.Awaiting(r.saved, d.Event) {
		res := r.saved[path]
		a := r.atPath(path, res)
		if a.step.Source == "" || a.step.Source == d.Source {
			return a, res, true
		}
	}
	return at{}, store.StepResult{}, false
}

// atPath rebuilds a paused step from the plan and its saved result, so an answer can finish it after a pause.
func (r *runner) atPath(path string, res store.StepResult) at {
	frame := frame{parent: r.run.RootSpan}
	return at{step: r.stepAt(path), path: path, span: res.SpanID, started: res.Started, frame: frame}
}

func (r *runner) complete(a at, res store.StepResult) {
	r.emitFinished(a, res)
	r.save(a.path, res)
}

// ErrMovedOn means a budget answer came after the run already moved on: it was raised, stopped or never parked.
var ErrMovedOn = errors.New("the run already moved on")

// ErrRaise means a raise was refused: not above the spend so far, or above the highest limit the agent allows.
var ErrRaise = ledger.ErrRaise

// BudgetAnswer is a person's word on a run parked at its budget: a new limit, or stop.
type BudgetAnswer = ledger.Answer

// AnswerBudget raises the limit of a run parked at its budget and resumes the step it parked on, or stops the run.
// The first answer wins: a later one is told the run already moved on. It never answers or changes an approval.
func (e *Engine) AnswerBudget(runID string, answer BudgetAnswer) error {
	resumed, err := e.answerBudgetLocked(runID, answer)
	if resumed && err == nil {
		e.resume(runID)
	}
	return err
}

func (e *Engine) answerBudgetLocked(runID string, answer BudgetAnswer) (bool, error) {
	defer e.runs.Lock(runID)()
	r, err := e.load(runID)
	if err != nil {
		return false, err
	}
	path, parked := ledger.ParkedStep(r.saved)
	if r.run.Status != store.RunWaiting || r.run.Reason != store.ReasonBudget || !parked {
		return false, fmt.Errorf("run %s: %w", runID, ErrMovedOn)
	}
	saved, _ := r.result(path)
	a := r.atPath(path, saved)
	if answer.Stop {
		r.stopAtBudget(a, answer.By, answer.By+" stopped the run at its budget")
		return false, r.failed()
	}
	if err := r.raise(a, saved.Parked, saved.ParkedField, answer); err != nil {
		return false, err
	}
	return true, r.failed()
}

// raise checks a new limit against the spend so far and the park setting's most, records it with budget.raised and
// sets the parked step to run again.
func (r *runner) raise(a at, envelope, reached string, answer BudgetAnswer) error {
	limit, spent := r.top.Budget.Run, r.ledger.Spent()
	if envelope == ledger.EnvelopeMonth {
		limit = r.top.Budget.Month
		if total, err := r.e.options.Spend.Month(r.top.Agent, store.MonthOf(r.e.options.Clock.Now())); err == nil {
			spent = total.Cost
		}
	}
	field, old, raised, err := ledger.Raise(limit, reached, spent, r.top.Budget.Park.Most, answer.Raise)
	if err != nil {
		return err
	}
	r.append(events.Event{Type: events.TypeCustom, Name: events.NameBudgetRaised, By: answer.By, Value: map[string]any{
		keyStep: ref(a), "by": answer.By, "envelope": envelope, "field": field, "old": old, "new": answer.Raise,
	}}, r.stepTrace(a))
	r.run.Raised = ledger.Keep(r.run.Raised, envelope, raised)
	saved, _ := r.result(a.path)
	r.save(a.path, store.StepResult{Status: store.StepRunning, Cost: saved.Cost, Resumed: true})
	r.run.Reason, r.run.ParkedAt = "", time.Time{}
	r.setStatus(store.RunRunning)
	return nil
}

// stopAtBudget ends a parked run as stopped, with budget.stopped naming who stopped it.
func (r *runner) stopAtBudget(a at, by, sentence string) {
	r.custom(a, events.NameBudgetStopped, map[string]any{
		keyStep: ref(a), keyReason: sentence, "by": by, keyRunTotal: ledger.OrNone(r.ledger.Spent()),
		keyBudget: r.top.Budget.Run,
	})
	r.complete(a, store.StepResult{Status: events.StatusStopped, Attempt: 1, Error: sentence})
	r.run.Reason, r.run.ParkedAt = "", time.Time{}
	r.endWithOutcome(flow{kind: flowStop, stoppedBy: ref(a), message: sentence}, nil)
}

// stopUnanswered stops every run parked at its budget that nobody answered within the park setting's wait, and fails
// each slow step whose ticket deadline passed with no answer.
func (e *Engine) stopUnanswered(now time.Time) error {
	return slowtool.SweepWaiting(e.options.Store, now, e.sweeps.First(),
		func(runID string) error { return e.stopIfDue(runID, now) },
		func(runID string) error { return e.expireTickets(runID, now) })
}

func (e *Engine) stopIfDue(runID string, now time.Time) error {
	defer e.runs.Lock(runID)()
	r, err := e.load(runID)
	if err != nil {
		return err
	}
	path, parked := ledger.ParkedStep(r.saved)
	if !parked || r.top.Budget == nil || r.top.Budget.Park == nil || r.run.Reason != store.ReasonBudget ||
		now.Before(r.run.ParkedAt.Add(r.top.Budget.Park.Wait.Value)) {
		return nil
	}
	saved, _ := r.result(path)
	r.stopAtBudget(r.atPath(path, saved), "the budget", fmt.Sprintf("nobody raised the budget within %s, so the "+
		"budget stopped the run", r.top.Budget.Park.Wait.Text))
	return r.failed()
}

// needsOf gives the fields a person settling a parked write as happened supplies: those its output schema requires.
func (e *Engine) needsOf(runID, path string) []string {
	r, err := e.load(runID)
	if err != nil {
		return nil
	}
	return answering.Needs(r.stepOutput(path))
}

// withHandOver makes a gate that stops with a hand-over tell the team it handed the run to.
func withHandOver(table map[string]kind) map[string]kind {
	gate := table[plan.KindGate]
	gate.leaf = (*runner).runGateHandingOver
	table[plan.KindGate] = gate
	return table
}

func (r *runner) runGateHandingOver(ctx context.Context, a at) store.StepResult {
	res := r.runGate(ctx, a)
	action := a.step.Otherwise
	if res.Status == events.StatusStopped && action != nil && action.Action == plan.ActionHandOver && action.To != "" {
		r.handOver(a, action)
	}
	return res
}

// ticketDeadline is the earliest deadline of the run's steps that wait on a ticket, kept on the run while it waits so
// the sweep finds a passed one without reading every run's steps; zero once the run no longer waits.
func (r *runner) ticketDeadline(status string) time.Time {
	if status != store.RunWaiting {
		return time.Time{}
	}
	return checkback.Sooner(slowtool.Earliest(r.savedSteps()), checkback.Earliest(r.savedSteps()))
}

// reminders is the engine as check-back reminders reach it.
func (e *Engine) reminders() checkback.Reminders {
	return checkback.Reminders{
		WorkerAt: checkback.Within(e.options.Workers.At), Own: e.Callbacks().Own, Ticket: e.AnswerTicket,
		Tickets: e.options.Tickets, Callback: e.AnswerCallback, Now: e.options.Clock.Now, Spawn: e.spawn,
		Failed: e.failedLater, Steps: e.options.Store, Lock: e.runs.Lock, Lag: slowtool.Grace,
		Arm: func(runID string, found ...wakes.Wake) { e.arm(slog.String("runId", runID), found...) },
	}
}

// owner is the run a check-back reminder asks for.
func (r *runner) owner() checkback.Owner {
	return checkback.Owner{Agent: r.run.Agent, Worker: r.run.Worker}
}

// Remind runs the check-back reminder a wake names from one keyed read of its step, never loading the whole run.
func (e *Engine) Remind(key wakes.StepKey) error {
	return e.reminders().Remind(context.Background(), key)
}

// savedSteps gives the run's step results, each with its path, which a result saved in this process does not carry.
func (r *runner) savedSteps() []store.StepResult {
	r.mu.Lock()
	defer r.mu.Unlock()
	found := make([]store.StepResult, 0, len(r.saved))
	for path, res := range r.saved {
		res.Path = path
		found = append(found, res)
	}
	return found
}

// armWaits arms a one-time sweep wake at the deadline of each step of the paused run that waits on a ticket, and the
// wake that stops it when it parked at its budget.
func (r *runner) armWaits() {
	r.e.arm(slog.String("runId", r.run.ID), slowtool.TicketWakes(r.run.ID, r.savedSteps())...)
	r.e.arm(slog.String("runId", r.run.ID), checkback.Wakes(r.run.ID, r.savedSteps(), slowtool.Grace)...)
	r.armParked()
}
