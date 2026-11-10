package modelcall

import (
	"fmt"
	"math"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/engine/grant"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const nanos = 1e9

// authorize runs before every attempt: the step's plan must grant the model's connection, and the run must not have
// reached its budget. A refusal ends the step with every cost it already spent.
func (c *call) authorize(entry models.Entry) (store.StepResult, bool) {
	needed := entry.Connection + ":read"
	if !slices.Contains(c.step.Connections, needed) {
		sentence := fmt.Sprintf("%s asks the model %s on connection %s, which agent.yaml does not grant. "+
			"Add %s under connections and build again", c.step.Agent, entry.ID(), entry.Connection, needed)
		c.host.Emit(events.NameGuardBlocked, map[string]any{keyReason: sentence})
		return c.result(store.StepResult{Status: events.StatusFailed, Error: grant.ErrNotGranted.Error() + ": " +
			sentence}), true
	}
	if sentence := c.budgetReached(); sentence != "" {
		return c.result(store.StepResult{Status: events.StatusFailed, Error: sentence}), true
	}
	return store.StepResult{}, false
}

// budgetReached gives the stated sentence once the run's spend, with what this step spent so far, has reached the run
// money or token budget, and emits budget.stopped the first time. Only the run envelope is enforced.
func (c *call) budgetReached() string {
	envelope := c.step.Budget
	if envelope == nil {
		return ""
	}
	total := c.host.Spent()
	total.Add(c.spent.Total())
	spent := total.Total()
	sentence := reached(envelope, spent)
	if sentence == "" {
		return ""
	}
	sentence = fmt.Sprintf("the run has %s, so step %s was not sent to a model and the run ends as failed",
		sentence, c.step.Path)
	if c.host.StopOnce(sentence) {
		c.host.Emit(events.NameBudgetStopped, map[string]any{
			keyReason: sentence, "runTotal": orNone(spent), "budget": envelope,
		})
	}
	return sentence
}

func orNone(spent *events.Cost) *events.Cost {
	if spent == nil {
		return &events.Cost{}
	}
	return spent
}

// reached says how a spend has reached a budget envelope, money first, and is empty while it has not.
func reached(envelope *plan.Envelope, spent *events.Cost) string {
	var amount float64
	var tokens int
	if spent != nil {
		tokens = spent.TokensIn + spent.TokensOut
		if spent.Money != nil {
			amount = spent.Money.Amount
		}
	}
	if money := envelope.Money; money != nil && math.Round(amount*nanos) >= math.Round(money.Amount*nanos) {
		return fmt.Sprintf("spent %s %s of its %s %s budget", trim(amount), money.Currency, trim(money.Amount),
			money.Currency)
	}
	if envelope.Tokens > 0 && tokens >= envelope.Tokens {
		return fmt.Sprintf("used %d of its %d token budget", tokens, envelope.Tokens)
	}
	return ""
}

func trim(amount float64) string {
	return fmt.Sprintf("%.4g", amount)
}
