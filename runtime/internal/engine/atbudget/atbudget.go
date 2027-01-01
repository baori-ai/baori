// Package atbudget is what a person's answer does to a run parked at its budget: a new limit under which the parked
// step runs again, the parked step alone finishing before the run ends, or a stop. The engine holds the run's lock
// around every call.
package atbudget

import (
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/finishing"
	"github.com/baori-ai/baori/runtime/internal/engine/ledger"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// ErrMovedOn means a budget answer came after the run already moved on: it was raised, stopped or never parked.
var ErrMovedOn = errors.New("the run already moved on")

// The fields the budget events share.
const (
	keyStep     = "step"
	keyBy       = "by"
	keyEnvelope = "envelope"
	keyField    = "field"
	keyReason   = "reason"
	keyRunTotal = "runTotal"
	keyBudget   = "budget"
)

// Held is a loaded run as the engine holds it.
type Held interface {
	Record() *store.Run
	Top() *plan.Plan
	Result(path string) (store.StepResult, bool)
	Save(path string, res store.StepResult)
	SetStatus(status string)
	// Failed is the store failure the run met, nil for none.
	Failed() error
	// Spent is what the run's saved steps cost.
	Spent() *events.Cost
	// Ref names the step at a path in an event.
	Ref(path string) *events.StepRef
	// Tell records an event under the step at a path, or under the run when the path is empty.
	Tell(path string, event events.Event)
	// StopAt ends the run as stopped at the step at a path, with the sentence that says why.
	StopAt(path, sentence string)
}

// Run is a run at its budget, with the limits its events state and its agent's month.
type Run struct {
	Held
	Stated *plan.Budget
	Spend  store.Spend
	Now    func() time.Time
}

// Answer carries out a person's word on a run parked at its budget and says whether the run goes on. The first answer
// wins: a later one is told the run already moved on.
func (r Run) Answer(saved map[string]store.StepResult, answer ledger.Answer) (bool, error) {
	path, parked := ledger.ParkedStep(saved)
	if record := r.Record(); record.Status != store.RunWaiting || record.Reason != store.ReasonBudget || !parked {
		return false, fmt.Errorf("run %s: %w", record.ID, ErrMovedOn)
	}
	if answer.Stop {
		r.stop(path, answer.By, answer.By+" stopped the run at its budget")
		return false, r.Failed()
	}
	if answer.Finish {
		return true, errors.Join(r.letFinish(path, saved[path], answer.By), r.Failed())
	}
	if err := r.raise(path, saved[path], answer); err != nil {
		return false, err
	}
	return true, r.Failed()
}

// StopIfDue stops a run parked at its budget that nobody answered within the park setting's wait.
func (r Run) StopIfDue(saved map[string]store.StepResult) error {
	path, parked := ledger.ParkedStep(saved)
	budget, record := r.Top().Budget, r.Record()
	if !parked || budget == nil || budget.Park == nil || record.Reason != store.ReasonBudget ||
		r.Now().Before(record.ParkedAt.Add(budget.Park.Wait.Value)) {
		return nil
	}
	r.stop(path, "the budget", fmt.Sprintf("nobody raised the budget within %s, so the budget stopped the run",
		budget.Park.Wait.Text))
	return r.Failed()
}

// raise checks a new limit against the spend so far and the park setting's most, records it with budget.raised and
// sets the parked step to run again. The new limit and the running status are saved in one write before the step is, so
// a guard that dies in between leaves a run whose next drive sets the step to run again.
func (r Run) raise(path string, step store.StepResult, answer ledger.Answer) error {
	budget, record := r.Top().Budget, r.Record()
	limit := budget.Run
	if step.Parked == ledger.EnvelopeMonth {
		limit = budget.Month
	}
	spent, err := r.spentOf(step.Parked)
	if err != nil {
		return fmt.Errorf("%w: %w", ledger.ErrRaise, err)
	}
	field, old, raised, err := ledger.Raise(limit, step.ParkedField, spent, budget.Park.Most, answer.Raise)
	if err != nil {
		return err
	}
	r.tell(path, answer.By, events.NameBudgetRaised, map[string]any{
		keyStep: r.Ref(path), keyBy: answer.By, keyEnvelope: step.Parked, keyField: field, "old": old, "new": answer.Raise,
	})
	record.Raised = ledger.Keep(record.Raised, step.Parked, raised)
	r.goesOn()
	if r.Failed() == nil {
		r.again(path)
	}
	return nil
}

// letFinish checks that the parked step fits the most the agent allows and then saves the promise with the run's new
// status, in one write. From there the run can only end after that step, whatever happens to this guard; the step is
// set to run again after it, and a drive that finds it still parked does so itself.
func (r Run) letFinish(path string, step store.StepResult, by string) error {
	month, err := r.spentOf(ledger.EnvelopeMonth)
	if err != nil {
		return fmt.Errorf("%w: %w", ledger.ErrFinish, err)
	}
	spent := map[string]*events.Cost{ledger.EnvelopeRun: r.Spent(), ledger.EnvelopeMonth: month}
	if err := ledger.Finishes(r.Top().Budget, path, spent, step.ParkedWorst); err != nil {
		return err
	}
	r.Record().Finish = &store.Finish{Step: path, By: by}
	r.goesOn()
	if err := r.Failed(); err != nil {
		return err
	}
	r.tell(path, by, events.NameBudgetFinishAllowed, map[string]any{
		keyStep: r.Ref(path), keyBy: by, keyEnvelope: step.Parked, keyField: step.ParkedField,
	})
	r.again(path)
	return nil
}

// stop ends a parked run as stopped, with budget.stopped naming who stopped it.
func (r Run) stop(path, by, sentence string) {
	r.tell(path, "", events.NameBudgetStopped, map[string]any{
		keyStep: r.Ref(path), keyReason: sentence, keyBy: by, keyRunTotal: ledger.OrNone(r.Spent()),
		keyBudget: r.Top().Budget.Run,
	})
	r.StopAt(path, sentence)
}

func (r Run) tell(path, by, name string, value map[string]any) {
	r.Tell(path, events.Event{Type: events.TypeCustom, Name: name, By: by, Value: value})
}

// goesOn takes the park off the run and sets it running.
func (r Run) goesOn() {
	record := r.Record()
	record.Reason, record.ParkedAt = "", time.Time{}
	r.SetStatus(store.RunRunning)
}

// again sets a parked step to run again, keeping what it already spent.
func (r Run) again(path string) {
	saved, _ := r.Result(path)
	r.Save(path, store.StepResult{Status: store.StepRunning, Cost: saved.Cost, Resumed: true})
}

// spentOf is what an envelope of the run holds so far: the run's saved steps, or the agent's month. A month that cannot
// be read is an error, as nobody can say then whether an answer fits it.
func (r Run) spentOf(envelope string) (*events.Cost, error) {
	if envelope != ledger.EnvelopeMonth || r.Spend == nil {
		return r.Spent(), nil
	}
	total, err := r.Spend.Month(r.Top().Agent, store.MonthOf(r.Now()))
	if err != nil {
		return nil, fmt.Errorf("what was spent this month cannot be read now, so nothing changed. Try again: %w", err)
	}
	return total.Cost, nil
}

// Rerun sets a step parked at the budget to run again when the run is not parked there any more: the guard died before
// it did so, after a person raised the budget or let the step finish, or a hold took the run off its park. A step whose
// budget is still reached parks again.
func (r Run) Rerun(saved map[string]store.StepResult) {
	if finish := r.Record().Finish; finish != nil {
		if r.parked().Parked != "" {
			r.again(finish.Step)
		}
		return
	}
	for path := range maps.Clone(saved) {
		if saved[path].Parked != "" && saved[path].Status == events.StatusWaiting && r.Record().Reason != store.ReasonBudget {
			r.again(path)
		}
	}
}

// parked is the saved result of the step a person let finish; empty when none was.
func (r Run) parked() store.StepResult {
	finish := r.Record().Finish
	if finish == nil {
		return store.StepResult{}
	}
	saved, _ := r.Result(finish.Step)
	return saved
}

// Say tells a step of the run whether it runs, as finishing.Say does.
func (r Run) Say(step finishing.Seen) finishing.Word {
	return finishing.Say(r.Record().Finish, r.parked(), step)
}

// Pending says that a loop holds the step a person let finish and that step has not ended.
func (r Run) Pending(loop string) bool {
	return finishing.Pending(r.Record().Finish, r.parked(), loop)
}

// HeldBack says that a pause of the run came only from the steps held back, so one more pass over the saved results
// says whether anything is left to start.
func (r Run) HeldBack() bool {
	return finishing.Held(r.Record().Finish, r.parked())
}

// Ended is where and why a finishing run stops: at the step a person let finish, naming who.
func (r Run) Ended() (*events.StepRef, string) {
	finish := r.Record().Finish
	return r.Ref(finish.Step), finishing.Sentence(finish, r.parked())
}

// End records that a finishing run is over, with budget.stopped, and gives where and why it stopped.
func (r Run) End() (*events.StepRef, string) {
	step, sentence := r.Ended()
	record := r.Record()
	record.Reason = store.ReasonFinished
	r.tell("", record.Finish.By, events.NameBudgetStopped, map[string]any{
		keyStep: step, keyReason: sentence, keyBy: record.Finish.By,
		keyRunTotal: ledger.OrNone(r.Spent()), keyBudget: r.Stated.Run,
	})
	return step, sentence
}
