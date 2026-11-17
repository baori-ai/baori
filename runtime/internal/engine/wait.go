package engine

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/ledger"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// runWait sleeps through the clock seam. In fakes mode the wait lasts at most shortenedWait, and the events say so.
func (r *runner) runWait(ctx context.Context, a at) store.StepResult {
	length, value, err := r.waitOf(a)
	if err != nil {
		return failureOf(err, 1)
	}
	r.custom(a, events.NameWaitStarted, value)
	if err := r.e.options.Clock.Sleep(ctx, r.waitLength(length)); err != nil {
		return failureOf(err, 1)
	}
	r.custom(a, events.NameWaitEnded, value)
	waited := a.step.For.Text
	if waited == "" {
		waited = a.step.Until
	}
	return store.StepResult{Status: events.StatusDone, Attempt: 1, Output: map[string]any{"waited": waited}}
}

func (r *runner) waitOf(a at) (time.Duration, map[string]any, error) {
	s := a.step
	value := map[string]any{keyStep: ref(a)}
	var length time.Duration
	switch {
	case !s.For.IsZero():
		length = s.For.Value
		value["for"] = s.For.Text
	case s.Until != "":
		until, err := time.Parse(time.RFC3339, s.Until)
		if err != nil {
			return 0, nil, fmt.Errorf("step %s has an until that is not a date and time: %w", a.path, err)
		}
		length = until.Sub(r.e.options.Clock.Now())
		value["until"] = until.UnixMilli()
	default:
		return 0, nil, fmt.Errorf("step %s is a wait with neither for nor until", a.path)
	}
	if r.waitLength(length) != length {
		value["shortened"] = true
	}
	return length, value, nil
}

// runWaitFor pauses the run. Nothing blocks: the run resumes through the store when Deliver finds it waiting.
func (r *runner) runWaitFor(_ context.Context, a at) store.StepResult {
	r.custom(a, events.NameWaitStarted, map[string]any{keyStep: ref(a), "event": a.step.Event})
	return store.StepResult{Status: events.StatusWaiting, Attempt: 1, Awaiting: a.step.Event}
}

// Delivery is an outside event. An empty RunID offers it to every run waiting for that event.
type Delivery struct {
	Event   string
	Source  string
	RunID   string
	Payload any
}

// Deliver gives an outside event to the runs waiting for it and resumes each one once. It returns how many took it; a
// second delivery of the same event finds nobody waiting and changes nothing.
func (e *Engine) Deliver(d Delivery) (int, error) {
	delivered := 0
	for _, status := range []string{store.RunRunning, store.RunWaiting} {
		runs, err := e.options.Store.Runs(status)
		if err != nil {
			return delivered, fmt.Errorf("listing %s runs: %w", status, err)
		}
		count, err := e.deliverToRuns(runs, d)
		delivered += count
		if err != nil {
			return delivered, err
		}
	}
	return delivered, nil
}

func (e *Engine) deliverToRuns(runs []store.Run, d Delivery) (int, error) {
	delivered := 0
	for _, run := range runs {
		if d.RunID != "" && d.RunID != run.ID {
			continue
		}
		took, err := e.deliverTo(run.ID, d)
		if err != nil {
			return delivered, err
		}
		if took {
			delivered++
		}
	}
	return delivered, nil
}

// deliverTo reads the run's saved results without its lock and takes the lock only when a step waits for the event,
// so a delivery never waits behind a run being driven that waits for nothing. When a drive holds the lock, the event
// is taken, and the run resumed, once the drive lets it go.
func (e *Engine) deliverTo(runID string, d Delivery) (bool, error) {
	seen, err := e.load(runID)
	if err != nil {
		return false, err
	}
	a, _, found := seen.awaiting(d)
	if !found {
		return false, nil
	}
	if err := checkAgainst(a.step.Payload, d.Payload); err != nil {
		return false, err
	}
	var took bool
	var failed error
	now := e.afterDrive(runID, func(later bool) {
		took, failed = e.deliverLocked(runID, d)
		if took && failed == nil {
			e.resume(runID)
		}
		if later {
			e.failedLater(runID, "an event could not be given to its run", failed)
		}
	})
	if !now {
		return true, nil
	}
	return took, failed
}

func (e *Engine) deliverLocked(runID string, d Delivery) (bool, error) {
	r, err := e.load(runID)
	if err != nil {
		return false, err
	}
	a, res, found := r.awaiting(d)
	if !found {
		return false, nil
	}
	r.custom(a, events.NameWaitEnded, map[string]any{keyStep: ref(a), "event": d.Event})
	done := res
	done.Status = events.StatusDone
	done.Output = d.Payload
	done.Awaiting = ""
	r.complete(a, done)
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
	defer e.lockRun(runID)()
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
	field, old, used, most := fieldOf(limit, reached, spent, r.top.Budget.Park.Most)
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
	r.run.Raised[envelope] = withField(limit, field, answer.Raise)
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

// fieldOf names the field a raise changes, the one the run reached, or money when that is not known and the envelope
// has it, with its limit, what is spent and the most.
func fieldOf(
	limit *plan.Envelope, reached string, spent *events.Cost, most *plan.Envelope,
) (string, float64, float64, float64) {
	if limit.Money != nil && reached != ledger.FieldTokens {
		var used float64
		if spent != nil && spent.Money != nil {
			used = spent.Money.Amount
		}
		var top float64
		if most != nil && most.Money != nil {
			top = most.Money.Amount
		}
		return ledger.FieldMoney, limit.Money.Amount, used, top
	}
	used := 0
	if spent != nil {
		used = spent.Tokens()
	}
	top := 0
	if most != nil {
		top = most.Tokens
	}
	return ledger.FieldTokens, float64(limit.Tokens), float64(used), float64(top)
}

func withField(limit *plan.Envelope, field string, value float64) *plan.Envelope {
	next := *limit
	if field == ledger.FieldMoney {
		next.Money = &plan.Money{Amount: value, Currency: limit.Money.Currency}
		return &next
	}
	next.Tokens = int(value)
	return &next
}

// raised lays the limits a person raised over the plan's budget.
func raised(budget *plan.Budget, by map[string]*plan.Envelope) *plan.Budget {
	if budget == nil || len(by) == 0 {
		return budget
	}
	next := *budget
	if run, ok := by[ledger.EnvelopeRun]; ok {
		next.Run = run
	}
	if month, ok := by[ledger.EnvelopeMonth]; ok {
		next.Month = month
	}
	return &next
}

// stopUnanswered stops every run parked at its budget that nobody answered within the park setting's wait.
func (e *Engine) stopUnanswered(now time.Time) error {
	runs, err := e.options.Store.Runs(store.RunWaiting)
	if err != nil {
		return fmt.Errorf("listing the waiting runs: %w", err)
	}
	found := []error{}
	for _, run := range runs {
		if run.Reason == store.ReasonBudget {
			found = append(found, e.stopIfDue(run.ID, now))
		}
	}
	return errors.Join(found...)
}

func (e *Engine) stopIfDue(runID string, now time.Time) error {
	defer e.lockRun(runID)()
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
