package ledger

import (
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// FieldOf names the field a raise changes, the one the run reached, or money when that is not known and the envelope
// has it, with its limit, what is spent and the most.
func FieldOf(
	limit *plan.Envelope, reached string, spent *events.Cost, most *plan.Envelope,
) (string, float64, float64, float64) {
	if limit.Money != nil && reached != FieldTokens {
		var used float64
		if spent != nil && spent.Money != nil {
			used = spent.Money.Amount
		}
		var top float64
		if most != nil && most.Money != nil {
			top = most.Money.Amount
		}
		return FieldMoney, limit.Money.Amount, used, top
	}
	used := 0
	if spent != nil {
		used = spent.Tokens()
	}
	top := 0
	if most != nil {
		top = most.Tokens
	}
	return FieldTokens, float64(limit.Tokens), float64(used), float64(top)
}

// WithField gives the limit with one field set to a new value.
func WithField(limit *plan.Envelope, field string, value float64) *plan.Envelope {
	next := *limit
	if field == FieldMoney {
		next.Money = &plan.Money{Amount: value, Currency: limit.Money.Currency}
		return &next
	}
	next.Tokens = int(value)
	return &next
}

// Raised lays the limits a person raised over the plan's budget.
func Raised(budget *plan.Budget, by map[string]*plan.Envelope) *plan.Budget {
	if budget == nil || len(by) == 0 {
		return budget
	}
	next := *budget
	if run, ok := by[EnvelopeRun]; ok {
		next.Run = run
	}
	if month, ok := by[EnvelopeMonth]; ok {
		next.Month = month
	}
	return &next
}
