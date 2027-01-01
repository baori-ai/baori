package ledger

import (
	"errors"
	"fmt"
	"math"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// ErrFinish means the parked step cannot finish: its worst case does not fit the most this agent allows.
var ErrFinish = errors.New("the step cannot finish")

// AtMost is the budget of a run whose parked step finishes: its run and month envelopes at the most the agent allows,
// or at their own limits where those are higher. The run's record keeps the limits as they were.
func AtMost(budget *plan.Budget) *plan.Budget {
	if budget == nil || budget.Park == nil || budget.Park.Most == nil {
		return budget
	}
	next := *budget
	next.Run, next.Month = lifted(budget.Run, budget.Park.Most), lifted(budget.Month, budget.Park.Most)
	return &next
}

func lifted(limit, most *plan.Envelope) *plan.Envelope {
	if limit == nil {
		return nil
	}
	next := *limit
	if limit.Money != nil && most.Money != nil && most.Money.Currency == limit.Money.Currency {
		amount := math.Max(limit.Money.Amount, most.Money.Amount)
		next.Money = &plan.Money{Amount: amount, Currency: limit.Money.Currency}
	}
	if limit.Tokens > 0 {
		next.Tokens = max(limit.Tokens, most.Tokens)
	}
	return &next
}

// Finishes refuses a finish whose step could cost more than the most the agent allows leaves, given what each
// envelope holds now. Nothing is held: the step's own call reserves it again.
func Finishes(budget *plan.Budget, step string, spent map[string]*events.Cost, worst *events.Cost) error {
	lifted := AtMost(budget)
	for _, limit := range []Limit{{EnvelopeRun, lifted.Run}, {EnvelopeMonth, lifted.Month}} {
		if limit.Envelope == nil {
			continue
		}
		if refusal := check(limit, spent[limit.Name], worst); refusal != nil {
			return fmt.Errorf("%w: %s. Raise the limit or stop the run", ErrFinish, refusal.noRoom(step))
		}
	}
	return nil
}

func (r *Refusal) noRoom(step string) string {
	who := map[string]string{EnvelopeRun: "the run", EnvelopeMonth: "the agent's month"}[r.Envelope]
	if r.Reached {
		return fmt.Sprintf("%s has %s, the highest this agent allows, so nothing is left for step %s", who,
			Reached(r.Limit, r.Total), step)
	}
	return fmt.Sprintf("step %s could cost up to %s, and %s has %s, the highest this agent allows", step,
		most(r.Field, r.Limit, r.Worst), who, left(r.Field, r.Limit, r.Total))
}
