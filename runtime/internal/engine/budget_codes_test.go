package engine_test

import (
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/spend"
)

// demoAgent is the agent of the month plans.
const demoAgent = "demo"

// budgetReached is the catalog code of a run its budget or month budget stopped.
const budgetReached = "budget_reached"

// expectBudgetCode checks a run ended failed with RUN_ERROR budget_reached, so it can be found by its code (P4-01).
func expectBudgetCode(b *bench, runID string) {
	b.t.Helper()
	last := lastEvent(b.t, b.events(runID))
	if b.status(runID) != store.RunFailed || last.Type != events.TypeRunError || last.Code != budgetReached {
		b.t.Fatalf("run %s ended with %s %q, want %s %s", b.status(runID), last.Type, last.Code, events.TypeRunError,
			budgetReached)
	}
}

// @obligation AC-1104
func TestAC1104ARunItsBudgetOrMonthBudgetStoppedEndsWithBudgetReached(t *testing.T) {
	t.Run("the budget refuses the first AI step", func(t *testing.T) {
		inBubble(t, func(b *bench) {
			expectBudgetCode(b, runLive(b, &scripted{answers: map[string][]models.Answer{}}, livePlan("0", aiSingle)))
		})
	})
	t.Run("the budget is spent after a step", func(t *testing.T) {
		inBubble(t, func(b *bench) {
			caller := &scripted{answers: map[string][]models.Answer{haiku: {
				answered(map[string]any{answerKey: "a"}, 2000), answered(map[string]any{answerKey: "b"}, 10),
			}}}
			expectBudgetCode(b, runLive(b, caller, livePlan("2", aiSingle, aiSecond)))
		})
	})
	t.Run("the month budget refuses the run", func(t *testing.T) {
		inBubble(t, func(b *bench) {
			record := spend.NewMemory()
			_ = record.Append(store.SpendEntry{
				Kind: store.SpendSettle, Agent: demoAgent, Month: store.MonthOf(time.Now()), Call: "earlier",
				Cost: &events.Cost{Money: &plan.Money{Amount: 3, Currency: fakeEUR}},
			})
			b.useSpend(&scripted{answers: map[string][]models.Answer{}}, record)
			p := decodePlan(t, monthPlan(`{"money":{"amount":3,"currency":"EUR"}}`, afterCode, aiSingle))
			expectBudgetCode(b, b.runToRest(p, map[string]any{}))
		})
	})
}
