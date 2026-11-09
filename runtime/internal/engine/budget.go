package engine

import (
	"fmt"
	"math"

	"github.com/baori-ai/baori/runtime/internal/engine/grant"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const nanos = 1e9

// authorizeModel runs before every attempt: the step's plan must grant the model's connection, and the run must not
// have reached its budget. A refusal ends the step with every cost it already spent.
func (r *runner) authorizeModel(a at, entry models.Entry, run *modelRun) (store.StepResult, bool) {
	needed := entry.Connection + ":read"
	around := r.planAround(a.path)
	if !contains(around.Connections, needed) {
		sentence := fmt.Sprintf("%s asks the model %s on connection %s, which agent.yaml does not grant. "+
			"Add %s under connections and build again", around.Agent, entry.ID(), entry.Connection, needed)
		r.custom(a, events.NameGuardBlocked, map[string]any{keyStep: ref(a), keyReason: sentence})
		return run.result(store.StepResult{Status: events.StatusFailed, Error: grant.ErrNotGranted.Error() + ": " +
			sentence}), true
	}
	if sentence := r.budgetReached(a, run); sentence != "" {
		return run.result(store.StepResult{Status: events.StatusFailed, Error: sentence}), true
	}
	return store.StepResult{}, false
}

func contains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

// budgetReached gives the stated sentence once the run's spend, with what this step spent so far, has reached the run
// money or token budget, and emits budget.stopped the first time. Only the run envelope is enforced.
func (r *runner) budgetReached(a at, run *modelRun) string {
	if r.top.Budget == nil || r.top.Budget.Run == nil {
		return ""
	}
	envelope := r.top.Budget.Run
	r.mu.Lock()
	total := r.spend
	r.mu.Unlock()
	total.Add(run.spent.Total())
	spent := total.Total()
	sentence := reached(envelope, spent)
	if sentence == "" {
		return ""
	}
	sentence = fmt.Sprintf("the run has %s, so step %s was not sent to a model and the run ends as failed",
		sentence, a.path)
	if r.markBudgetStopped(sentence) {
		r.custom(a, events.NameBudgetStopped, map[string]any{
			keyStep: ref(a), keyReason: sentence, "runTotal": orNone(spent), "budget": envelope,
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

// markBudgetStopped records the run's budget stop and says whether this was the first.
func (r *runner) markBudgetStopped(sentence string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	first := r.budgetStop == ""
	if first {
		r.budgetStop = sentence
	}
	return first
}

// budgetStopped gives the stated sentence once the run reached its budget, empty before.
func (r *runner) budgetStopped() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.budgetStop
}
