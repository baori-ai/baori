package engine

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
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
	"github.com/baori-ai/baori/runtime/internal/tickets"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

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
	answers, err := r.e.options.Store.TicketAnswers(r.run.ID)
	if err != nil {
		return failureOf(err, 1)
	}
	fits := func(payload any) error { return checkAgainst(a.step.Payload, payload) }
	held, found := earlyevent.Take(answers, a.step.Event, a.step.Source, fits)
	if !found {
		return store.StepResult{Status: events.StatusWaiting, Attempt: 1, Awaiting: a.step.Event}
	}
	r.custom(a, events.NameWaitEnded, map[string]any{keyStep: ref(a), keyEvent: a.step.Event})
	_, payload := earlyevent.Parts(held)
	took := &store.Took{Path: held.Path, Attempt: held.Attempt}
	return store.StepResult{Status: events.StatusDone, Attempt: 1, Output: payload, Took: took}
}

// Delivery is an outside event. An empty RunID offers it to every run waiting for that event.
type Delivery struct {
	Event   string
	Source  string
	RunID   string
	Payload any
	// Took names the held early event this delivery gives again; it is never held a second time.
	Took *store.Took
}

// Delivered is what one delivery did: how many runs took the event, and how many have it queued behind the run's
// drive, to take it once the drive lets the run go if a step still waits for it then.
type Delivered struct {
	Taken  int `json:"delivered"`
	Queued int `json:"queued"`
}

// Deliver gives an outside event to the runs waiting for it and resumes each one once. It says how many took it and
// how many have it queued; a second delivery of the same event finds nobody waiting and changes nothing.
func (e *Engine) Deliver(d Delivery) (Delivered, error) {
	got := Delivered{}
	for _, status := range []string{store.RunRunning, store.RunWaiting} {
		runs, err := e.options.Store.Runs(status)
		if err != nil {
			return got, fmt.Errorf("listing %s runs: %w", status, err)
		}
		if err := e.deliverToRuns(runs, d, &got); err != nil {
			return got, err
		}
	}
	return got, nil
}

func (e *Engine) deliverToRuns(runs []store.Run, d Delivery, got *Delivered) error {
	for _, run := range runs {
		if d.RunID != "" && d.RunID != run.ID {
			continue
		}
		if err := e.deliverTo(run.ID, d, got); err != nil {
			return err
		}
	}
	return nil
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
		return earlyevent.Hold(e.options.Store, earlyevent.Early{
			RunID: d.RunID, Event: d.Event, Source: d.Source, Payload: d.Payload, At: e.options.Clock.Now(),
			Again: d.Took != nil,
		})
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

func (e *Engine) deliverLocked(runID string, d Delivery) (bool, error) {
	r, err := e.load(runID)
	if err != nil {
		return false, err
	}
	a, res, found := r.awaiting(d)
	if !found || r.run.Status == store.RunHeld {
		return false, nil
	}
	r.custom(a, events.NameWaitEnded, map[string]any{keyStep: ref(a), "event": d.Event})
	done := res
	done.Status = events.StatusDone
	done.Output = d.Payload
	done.Awaiting, done.Took = "", d.Took
	r.complete(a, callback.Done(res, done, modelHost{r: r, a: a}))
	return true, r.failed()
}

func (r *runner) awaiting(d Delivery) (at, store.StepResult, bool) {
	for _, path := range slices.Sorted(maps.Keys(r.saved)) {
		res := r.saved[path]
		if res.Status != events.StatusWaiting || res.Awaiting != d.Event {
			continue
		}
		a := r.atPath(path, res)
		if a.step.Source == "" || a.step.Source == d.Source {
			return a, res, true
		}
	}
	return at{}, store.StepResult{}, false
}

// atPath rebuilds a paused step from the plan and its saved result, so an answer can finish it after a pause.
func (r *runner) atPath(path string, res store.StepResult) at {
	var step *plan.Step
	plan.Walk(r.top, func(found string, s *plan.Step) {
		if found == path {
			step = s
		}
	})
	return at{step: step, path: path, span: res.SpanID, started: res.Started, frame: frame{parent: r.run.RootSpan}}
}

func (r *runner) complete(a at, res store.StepResult) {
	r.emitFinished(a, res)
	r.save(a.path, res)
}

// ErrMovedOn means a budget answer came after the run already moved on: it was raised, stopped or never parked.
var ErrMovedOn = errors.New("the run already moved on")

// ErrRaise means a raise was refused: not above the spend so far, or above the highest limit the agent allows.
var ErrRaise = errors.New("the raise was refused")

// BudgetAnswer is a person's word on a run parked at its budget: a new limit, or stop.
type BudgetAnswer struct {
	Raise float64
	Stop  bool
	By    string
}

// AnswerBudget raises the limit of a run parked at its budget and resumes the step it parked on, or stops the run.
// The first answer wins: a later one is told the run already moved on. It never answers or changes an approval.
func (e *Engine) AnswerBudget(runID string, answer BudgetAnswer) error {
	resumed, err := e.answerBudgetLocked(runID, answer)
	if err != nil {
		return err
	}
	if resumed {
		e.resume(runID)
	}
	return nil
}

func (e *Engine) answerBudgetLocked(runID string, answer BudgetAnswer) (bool, error) {
	defer e.runs.Lock(runID)()
	r, err := e.load(runID)
	if err != nil {
		return false, err
	}
	path, parked := r.parkedStep()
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

// parkedStep finds the AI step the run parked on.
func (r *runner) parkedStep() (string, bool) {
	for path, res := range r.saved {
		if res.Status == events.StatusWaiting && res.Parked != "" {
			return path, true
		}
	}
	return "", false
}

// raise checks a new limit against the spend so far and the park setting's most, records it with budget.raised and
// sets the parked step to run again.
func (r *runner) raise(a at, envelope, reached string, answer BudgetAnswer) error {
	limit := r.top.Budget.Run
	spent := r.ledger.Spent()
	if envelope == ledger.EnvelopeMonth {
		limit = r.top.Budget.Month
		if total, err := r.e.options.Spend.Month(r.top.Agent, store.MonthOf(r.e.options.Clock.Now())); err == nil {
			spent = total.Cost
		}
	}
	field, old, used, most := ledger.FieldOf(limit, reached, spent, r.top.Budget.Park.Most)
	if answer.Raise <= used || answer.Raise > most {
		return fmt.Errorf("%w: a new %s limit must be above the %s spent so far and at most %s, the highest this "+
			"agent allows", ErrRaise, field, ledger.Trim(used), ledger.Trim(most))
	}
	r.append(events.Event{Type: events.TypeCustom, Name: events.NameBudgetRaised, By: answer.By, Value: map[string]any{
		keyStep: ref(a), "by": answer.By, "envelope": envelope, "field": field, "old": old, "new": answer.Raise,
	}}, r.stepTrace(a))
	if r.run.Raised == nil {
		r.run.Raised = map[string]*plan.Envelope{}
	}
	r.run.Raised[envelope] = ledger.WithField(limit, field, answer.Raise)
	r.save(a.path, store.StepResult{Status: store.StepRunning, Cost: r.savedCost(a.path), Resumed: true})
	r.run.Reason, r.run.ParkedAt = "", time.Time{}
	r.setStatus(store.RunRunning)
	return nil
}

// stopAtBudget ends a parked run as stopped, with budget.stopped naming who stopped it.
func (r *runner) stopAtBudget(a at, by, sentence string) {
	r.custom(a, events.NameBudgetStopped, map[string]any{
		keyStep: ref(a), keyReason: sentence, "by": by, keyRunTotal: orNone(r.ledger.Spent()), keyBudget: r.top.Budget.Run,
	})
	r.complete(a, store.StepResult{Status: events.StatusStopped, Attempt: 1, Error: sentence})
	r.run.Reason, r.run.ParkedAt = "", time.Time{}
	r.endWithOutcome(flow{kind: flowStop, stoppedBy: ref(a), message: sentence}, nil)
}

// stopUnanswered stops every run parked at its budget that nobody answered within the park setting's wait, and fails
// each slow step whose ticket deadline passed with no answer.
func (e *Engine) stopUnanswered(now time.Time) error {
	runs, err := e.options.Store.Runs(store.RunWaiting)
	if err != nil {
		return fmt.Errorf("listing the waiting runs: %w", err)
	}
	found, first := []error{}, e.sweeps.First()
	for _, run := range runs {
		if run.Reason == store.ReasonBudget {
			found = append(found, e.stopIfDue(run.ID, now))
		}
		if slowtool.DueRun(run, now, first) {
			found = append(found, e.expireTickets(run.ID, now))
		}
	}
	return errors.Join(found...)
}

func (e *Engine) stopIfDue(runID string, now time.Time) error {
	defer e.runs.Lock(runID)()
	r, err := e.load(runID)
	if err != nil {
		return err
	}
	path, parked := r.parkedStep()
	if !parked || r.top.Budget == nil || r.top.Budget.Park == nil || r.run.Reason != store.ReasonBudget ||
		now.Before(r.run.ParkedAt.Add(r.top.Budget.Park.Wait.Value)) {
		return nil
	}
	saved, _ := r.result(path)
	r.stopAtBudget(r.atPath(path, saved), "the budget", fmt.Sprintf("nobody raised the budget within %s, so the "+
		"budget stopped the run", r.top.Budget.Park.Wait.Text))
	return r.failed()
}

func (r *runner) savedCost(path string) *events.Cost {
	saved, _ := r.result(path)
	return saved.Cost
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
	deadline, check := slowtool.Earliest(r.savedSteps()), checkback.Earliest(r.savedSteps())
	if deadline.IsZero() || (!check.IsZero() && check.Before(deadline)) {
		return check
	}
	return deadline
}

// checkBacks fires the due check-back reminders of a waiting run, under its lock: a finished job is answered through
// first answer wins once the lock is free, and a job not ready keeps exactly one next reminder.
// A check that fails is logged, and the next reminder is armed all the same.
func (e *Engine) checkBacks(r *runner, now time.Time) {
	checker, _ := e.checker(r.run.Worker)
	c := e.checking(checker, e.later(e.AnswerTicket))
	c.Callback = e.later(e.AnswerCallback)
	for _, res := range checkback.Due(r.savedSteps(), now) {
		next, err := c.Fire(context.Background(), checkback.Reminder{
			Agent: r.run.Agent, Result: res, Input: res.Input, Every: checkback.EveryOf(res),
		})
		if errors.Is(err, checkback.ErrNoCheck) {
			continue
		}
		r.save(res.Path, next)
		e.arm(slog.String("runId", r.run.ID), checkback.Wakes(r.run.ID, []store.StepResult{next}, slowtool.Grace)...)
		e.failedLater(r.run.ID, "a check-back reminder could not ask its check", err)
	}
}

// later answers a check-back's finding once the run's lock is free, logging what could not be given.
func (e *Engine) later(answer func(tickets.Ref, any) (bool, error)) func(tickets.Ref, any) (bool, error) {
	return func(ref tickets.Ref, payload any) (bool, error) {
		e.spawn(func(context.Context) {
			_, err := answer(ref, payload)
			e.failedLater(ref.RunID, "a check-back answer could not be given to its run", err)
		})
		return true, nil
	}
}

// checker gives the worker of a generation when it runs a slow tool's check.
func (e *Engine) checker(generation int) (checkback.Checker, bool) {
	checker, ok := any(e.options.Workers.At(generation)).(checkback.Checker)
	return checker, ok
}

// owner is the run a check-back reminder asks for.
func (r *runner) owner() checkback.Owner {
	return checkback.Owner{Agent: r.run.Agent, Worker: r.run.Worker}
}

func (e *Engine) checking(checker checkback.Checker, answer func(tickets.Ref, any) (bool, error)) checkback.Checking {
	c := checkback.Checking{
		Worker: checker, Answer: answer, Now: e.options.Clock.Now, Own: e.callbacks().Own, Callback: e.AnswerCallback,
	}
	if e.options.Tickets != nil {
		c.Mint = e.options.Tickets.Mint
	}
	return c
}

// Remind runs the check-back reminder a wake names from one keyed read of its step, never loading the whole run.
func (e *Engine) Remind(key wakes.StepKey) error {
	keyed := checkback.Keyed{
		Checking: e.checking(nil, e.AnswerTicket), Steps: e.options.Store, Lock: e.runs.Lock, Lag: slowtool.Grace,
		WorkerAt: e.checker, Arm: func(found ...wakes.Wake) { e.arm(slog.String("runId", key.Run), found...) },
	}
	return keyed.Remind(context.Background(), key)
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
