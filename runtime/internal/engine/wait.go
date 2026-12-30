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
	"github.com/baori-ai/baori/runtime/internal/engine/finishing"
	"github.com/baori-ai/baori/runtime/internal/engine/ledger"
	"github.com/baori-ai/baori/runtime/internal/engine/slowtool"
	"github.com/baori-ai/baori/runtime/internal/engine/split"
	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/engine/waitdue"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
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
	taken, found, err := earlyevent.Taken(r.e.options.Store, r.run.ID, a.step.Event, a.step.Source,
		func(payload any) error { return checkAgainst(a.step.Payload, payload) })
	if err != nil {
		return failureOf(err, 1)
	}
	if !found {
		return waitdue.Parked(a.step, r.e.options.Clock.Now())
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
	got, reached := Delivered{}, false
	for _, status := range []string{store.RunRunning, store.RunWaiting} {
		runs, err := e.options.Store.Runs(status)
		if err != nil {
			return got, fmt.Errorf("listing %s runs: %w", status, err)
		}
		for _, run := range runs {
			if d.RunID != "" && d.RunID != run.ID {
				continue
			}
			reached = true
			if err := e.deliverTo(run.ID, d, &got); err != nil {
				return got, err
			}
		}
	}
	if reached {
		return got, nil
	}
	return got, e.deadlines().LateForEnded(d)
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
		return e.deadlines().NotAwaited(acting{seen}, d)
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
			e.failedLater(runID, "an event could not be given to its run", waitdue.NotLate(failed))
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
	if !found {
		return false, waitdue.Late(acting{r}, d)
	}
	if r.run.Status == store.RunHeld {
		return false, nil
	}
	if err := checkAgainst(a.step.Payload, d.Payload); err != nil {
		return false, err
	}
	attempt := wakes.StepKey{Run: runID, Path: a.path, Attempt: res.Attempt}
	if err := waitdue.Claim(e.options.Store, attempt, a.step, d); err != nil {
		return false, err
	}
	e.deadlines().Cancel(runID, res)
	r.custom(a, events.NameWaitEnded, map[string]any{keyStep: ref(a), "event": d.Event})
	done := res
	done.Status, done.Output, done.Awaiting, done.Took = events.StatusDone, d.Payload, "", d.Took
	r.complete(a, callback.Done(res, done, modelHost{r: r, a: a}))
	return true, r.failed()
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

// ErrFinish means the parked step was not let finish: its worst case does not fit the most the agent allows.
var ErrFinish = ledger.ErrFinish

// BudgetAnswer is a person's word on a run parked at its budget: a new limit, finish the parked step, or stop.
type BudgetAnswer = ledger.Answer

// AnswerBudget raises the limit of a run parked at its budget and resumes the step it parked on, lets only that step
// finish and then ends the run, or stops the run.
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
	if answer.Finish {
		return true, errors.Join(r.letFinish(a, saved, answer.By), r.failed())
	}
	if err := r.raise(a, saved.Parked, saved.ParkedField, answer); err != nil {
		return false, err
	}
	return true, r.failed()
}

// raise checks a new limit against the spend so far and the park setting's most, records it with budget.raised and
// sets the parked step to run again.
func (r *runner) raise(a at, envelope, reached string, answer BudgetAnswer) error {
	limit, spent := r.top.Budget.Run, r.spentOf(envelope)
	if envelope == ledger.EnvelopeMonth {
		limit = r.top.Budget.Month
	}
	field, old, raised, err := ledger.Raise(limit, reached, spent, r.top.Budget.Park.Most, answer.Raise)
	if err != nil {
		return err
	}
	r.append(events.Event{Type: events.TypeCustom, Name: events.NameBudgetRaised, By: answer.By, Value: map[string]any{
		keyStep: ref(a), "by": answer.By, keyEnvelope: envelope, keyField: field, "old": old, "new": answer.Raise,
	}}, r.stepTrace(a))
	r.run.Raised = ledger.Keep(r.run.Raised, envelope, raised)
	r.runAgain(a.path)
	r.run.Reason, r.run.ParkedAt = "", time.Time{}
	r.setStatus(store.RunRunning)
	return nil
}

// runAgain sets a parked step to run again, keeping what it already spent.
func (r *runner) runAgain(path string) {
	saved, _ := r.result(path)
	r.save(path, store.StepResult{Status: store.StepRunning, Cost: saved.Cost, Resumed: true})
}

// spentOf is what an envelope of the run holds so far: the run's saved steps, or the agent's month.
func (r *runner) spentOf(envelope string) *events.Cost {
	if envelope == ledger.EnvelopeMonth && r.e.options.Spend != nil {
		total, err := r.e.options.Spend.Month(r.top.Agent, store.MonthOf(r.e.options.Clock.Now()))
		if err == nil {
			return total.Cost
		}
	}
	return r.ledger.Spent()
}

// letFinish checks that the parked step fits the most the agent allows and then saves the promise with the run's new
// status, in one write. From there the run can only end after that step, whatever happens to this guard; the step is
// set to run again after it, and a drive that finds it still parked does so itself.
func (r *runner) letFinish(a at, saved store.StepResult, by string) error {
	spent := map[string]*events.Cost{
		ledger.EnvelopeRun: r.spentOf(ledger.EnvelopeRun), ledger.EnvelopeMonth: r.spentOf(ledger.EnvelopeMonth),
	}
	if err := ledger.Finishes(r.top.Budget, a.path, spent, saved.ParkedWorst); err != nil {
		return err
	}
	r.run.Finish = &store.Finish{Step: a.path, By: by}
	r.run.Reason, r.run.ParkedAt = "", time.Time{}
	r.setStatus(store.RunRunning)
	if err := r.failed(); err != nil {
		return err
	}
	r.append(events.Event{
		Type: events.TypeCustom, Name: events.NameBudgetFinishAllowed, By: by, Value: map[string]any{
			keyStep: ref(a), "by": by, keyEnvelope: saved.Parked, keyField: saved.ParkedField,
		},
	}, r.stepTrace(a))
	r.runAgain(a.path)
	return nil
}

// finishParked sets the step a person let finish to run again when the guard died before it did.
func (r *runner) finishParked() {
	if saved, _ := r.result(r.run.Finish.Step); saved.Parked != "" {
		r.runAgain(r.run.Finish.Step)
	}
}

// barred holds back every step of a finishing run but the one a person let finish, as finishing.Say says.
func (r *runner) barred(path string, saved store.StepResult, known bool) (flow, bool) {
	finish := r.run.Finish
	if finish == nil {
		return flow{}, false
	}
	parked, _ := r.result(finish.Step)
	switch finishing.Say(finish, parked, finishing.Seen{Path: path, Result: saved, Known: known}) {
	case finishing.Waits:
		return flow{kind: flowPause, status: store.RunWaiting}, true
	case finishing.Stops:
		return r.finishedStop(finish, parked), true
	case finishing.Goes:
	}
	return flow{}, false
}

// finishedStop is the ending of a finishing run: stopped at the step a person let finish, naming who.
func (r *runner) finishedStop(finish *store.Finish, parked store.StepResult) flow {
	step := &events.StepRef{ID: finish.Step, Path: finish.Step}
	if s := r.stepAt(finish.Step); s != nil {
		step = ref(at{step: s, path: finish.Step})
	}
	return flow{kind: flowStop, stoppedBy: step, message: finishing.Sentence(finish, parked)}
}

// heldBack says that a drive of a finishing run paused only for the steps held back, so one more pass over the saved
// results says whether anything is left to start.
func (r *runner) heldBack(final flow) bool {
	if final.kind != flowPause || final.status != store.RunWaiting || r.run.Finish == nil {
		return false
	}
	parked, _ := r.result(r.run.Finish.Step)
	return finishing.Held(r.run.Finish, parked)
}

// endFinishing gives a finishing run its ending: stopped with who let the step finish, whatever held it back or
// failed, or completed when the parked step was the last one. A cut-off drive and a control keep their own ending.
func (r *runner) endFinishing(ctx context.Context, final flow) flow {
	own := final.kind == flowStop && final.stoppedBy != nil || final.kind == flowFail && !final.cutOff && ctx.Err() == nil
	if r.run.Finish == nil || !own && !r.heldBack(final) || r.failed() != nil {
		return final
	}
	parked, _ := r.result(r.run.Finish.Step)
	stop := r.finishedStop(r.run.Finish, parked)
	r.run.Reason = store.ReasonFinished
	r.append(events.Event{
		Type: events.TypeCustom, Name: events.NameBudgetStopped, By: r.run.Finish.By, Value: map[string]any{
			keyStep: stop.stoppedBy, keyReason: stop.message, "by": r.run.Finish.By,
			keyRunTotal: ledger.OrNone(r.ledger.Spent()), keyBudget: r.stated.Run,
		},
	}, r.rootTrace())
	return stop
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

// owner is the run a check-back reminder or a parked callback asks for.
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
	return store.WithPaths(r.saved)
}

// armWaits arms a one-time sweep wake at the deadline of each step of the paused run that waits on a ticket, the
// wake that stops it when it parked at its budget, and the keyed wake at the deadline of each parked waitFor step.
func (r *runner) armWaits() {
	r.e.arm(slog.String("runId", r.run.ID), slowtool.TicketWakes(r.run.ID, r.savedSteps())...)
	r.e.arm(slog.String("runId", r.run.ID), checkback.Wakes(r.run.ID, r.savedSteps(), slowtool.Grace)...)
	r.armParked()
	r.e.deadlines().Arm(r.run.ID, r.savedSteps())
}

// WaitDue ends the parked waitFor step a wait-deadline wake names by its otherwise, once, as waitdue.Deadlines.Due
// says. The guard registers it as the keyed handler of wakes.WaitDeadlinePrefix.
func (e *Engine) WaitDue(_ context.Context, name string) error {
	return e.deadlines().Due(name)
}

// Expire saves a parked waitFor step as expired, telling the team first when its otherwise hands the run over. The
// drive that resumes the run then applies the otherwise: stop, continue or hand over.
func (a acting) Expire(res store.StepResult, deadline time.Time) (bool, error) {
	at := a.r.atPath(res.Path, res)
	a.r.custom(at, events.NameWaitEnded, map[string]any{keyStep: refAt(at, res.Attempt), keyEvent: at.step.Event})
	if text, ok := waitdue.HandOverText(at.step, a.r.run.ID, a.r.top.Agent, titleOf(at), deadline); ok {
		a.r.tellTeam(at, at.step.Otherwise, text)
	}
	a.r.complete(at, waitdue.Expired(at.step, res, deadline))
	return a.r.run.Status == store.RunWaiting, a.r.failed()
}

// Resume goes on with a run another version of the guard handed to this one, from its record.
func (e *Engine) Resume(runID string) { e.resume(runID) }

// ParkUnavailable parks a run that no version here may go on with, and says why in words a person reads.
func (e *Engine) ParkUnavailable(runID, sentence string) error {
	defer e.runs.Lock(runID)()
	r, err := e.load(runID)
	if err != nil || finalStatus(r.run.Status) {
		return err
	}
	a := at{step: &r.top.Steps[0], path: r.top.Steps[0].ID, frame: frame{parent: r.run.RootSpan}}
	for _, res := range r.savedSteps() {
		if res.Status == events.StatusWaiting || res.Status == events.StatusParked {
			a = r.atPath(res.Path, res)
		}
	}
	r.custom(a, events.NameRunParked, map[string]any{
		keyStep: ref(a), keyReason: events.ParkVersionUnavailable, keySentence: sentence,
	})
	r.run.Reason = events.ParkVersionUnavailable
	r.setStatus(store.RunParked)
	return r.failed()
}
