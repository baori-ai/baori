package ledger

import (
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// RunLimits are the run envelopes a ledger enforces on every model call of a run with this budget.
func RunLimits(budget *plan.Budget) []Limit {
	if budget == nil {
		return nil
	}
	return []Limit{{Name: EnvelopeRun, Envelope: budget.Run}}
}

// ForRun gives the ledger of a run: its run envelopes, and the agent's month when one is enforced, nil when not.
func ForRun(month *Spend, budget *plan.Budget) *Ledger {
	if month == nil {
		return New(nil, RunLimits(budget)...)
	}
	return New(month, RunLimits(budget)...)
}

// MonthSentence is what a run refused by its agent's month before any step is told.
func MonthSentence(agent string, refusal *Refusal) string {
	what := refusal.Used
	if what == "" {
		what = Reached(refusal.Limit, refusal.Total)
	}
	return fmt.Sprintf("the month budget of %s refuses the run before any step: the agent has %s", agent, what)
}

// TimeRefused refuses a model call once the run's time budget has passed.
func TimeRefused(budget *plan.Budget, elapsed time.Duration) *Refusal {
	if budget == nil {
		return nil
	}
	return Limited(EnvelopeRun, budget.Run, 0, elapsed)
}

// CallLimit cuts a model call off when the run's time budget passes during it: the step's own limit, or the time the
// budget has left when that is sooner.
func CallLimit(limit time.Duration, budget *plan.Budget, elapsed time.Duration) time.Duration {
	if budget == nil || budget.Run == nil || budget.Run.Time.Value <= 0 {
		return limit
	}
	left := max(budget.Run.Time.Value-elapsed, time.Nanosecond)
	if limit <= 0 || left < limit {
		return left
	}
	return limit
}

// OrNone gives a cost, or a zero cost for none.
func OrNone(cost *events.Cost) *events.Cost {
	if cost == nil {
		return &events.Cost{}
	}
	return cost
}
