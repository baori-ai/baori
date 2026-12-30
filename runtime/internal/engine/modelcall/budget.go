package modelcall

import (
	"fmt"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/engine/grant"
	"github.com/baori-ai/baori/runtime/internal/engine/ledger"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const (
	runEnding  = "the run ends as failed"
	parkEnding = "the run waits for a person to raise the limit or stop it"
)

// authorize runs before every attempt: the step's plan must grant the model's connection, and the ledger must hold the
// call's worst case within every envelope of the step. A refusal ends the step with every cost it already spent.
func (c *call) authorize(entry models.Entry, req models.Request, id string) (store.StepResult, bool) {
	needed := entry.Connection + ":read"
	if !slices.Contains(c.step.Connections, needed) {
		sentence := fmt.Sprintf("%s asks the model %s on connection %s, which agent.yaml does not grant. "+
			"Add %s under connections and build again", c.step.Agent, entry.ID(), entry.Connection, needed)
		c.host.Emit(events.NameGuardBlocked, map[string]any{keyReason: sentence})
		return c.result(store.StepResult{Status: events.StatusFailed, Error: grant.ErrNotGranted.Error() + ": " +
			sentence}), true
	}
	worst := entry.MostCost(req)
	refusal := c.host.Reserve(id, worst)
	if refusal == nil {
		return store.StepResult{}, false
	}
	if sentence := refusal.Sentence(c.step.Path, parkEnding); c.host.Park(refusal, sentence) {
		return c.result(store.StepResult{
			Status: events.StatusWaiting, Error: sentence, NoFallback: true, Parked: refusal.Envelope,
			ParkedField: refusal.Field, ParkedWorst: refusal.Worst,
		}), true
	}
	if sentence := c.budgetRefused(refusal); sentence != "" {
		return c.result(store.StepResult{Status: events.StatusFailed, Error: sentence}), true
	}
	return store.StepResult{}, false
}

// budgetRefused gives the stated sentence of a refused call, emitting budget.stopped the first time the run is
// stopped. A call refused because a sibling holds the remaining budget takes the same path as any other budget stop.
func (c *call) budgetRefused(refusal *ledger.Refusal) string {
	sentence := refusal.Sentence(c.step.Path, runEnding)
	if c.host.StopOnce(sentence) {
		c.host.Emit(events.NameBudgetStopped, map[string]any{
			keyReason: sentence, "runTotal": refusal.Total, "budget": refusal.Limit,
		})
	}
	return sentence
}

// settle closes an attempt's reservation: a provider error that billed nothing releases it, anything else settles at
// its cost, an estimate for a call that was cut off.
func (c *call) settle(id string, answer models.Answer, cost *events.Cost, estimate bool) {
	billed := answer.TokensIn + answer.TokensOut + answer.CacheWrite + answer.CacheRead
	if !estimate && billed == 0 && answer.Outcome != models.OutcomeAnswered {
		c.host.Settle(id, nil, false)
		return
	}
	c.host.Settle(id, cost, estimate)
}
