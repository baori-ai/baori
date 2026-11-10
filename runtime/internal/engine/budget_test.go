package engine_test

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

func costOf(b *bench, runID string) float64 {
	b.t.Helper()
	updates := customOf(b.events(runID), events.NameCostUpdated)
	if len(updates) == 0 {
		return 0
	}
	return updates[len(updates)-1]["runTotal"].(*events.Cost).Money.Amount
}

func TestAC4ARunOneCentBelowItsBudgetRunsTheNextAIStep(t *testing.T) {
	inBubble(t, func(b *bench) {
		caller := &scripted{answers: map[string][]models.Answer{haiku: {
			answered(map[string]any{answerKey: "a"}, 10), answered(map[string]any{answerKey: "b"}, 10),
		}}}
		runID := runLive(b, caller, livePlan("0.02", aiSingle, aiSecond))
		if len(caller.calls) != 2 || b.status(runID) != store.RunCompleted {
			t.Fatalf("calls %d, run %s", len(caller.calls), b.status(runID))
		}
	})
}

func TestAC4SpendEqualToTheBudgetRefusesTheNextAIStepAndFailsTheRun(t *testing.T) {
	inBubble(t, func(b *bench) {
		caller := &scripted{answers: map[string][]models.Answer{haiku: {
			answered(map[string]any{answerKey: "a"}, 10), answered(map[string]any{answerKey: "b"}, 10),
		}}}
		runID := runLive(b, caller, livePlan("0.01", aiSingle, aiSecond))
		stopped := customOf(b.events(runID), events.NameBudgetStopped)
		if len(caller.calls) != 1 || len(stopped) != 1 || b.status(runID) != store.RunFailed {
			t.Fatalf("calls %d, stopped %v, run %s", len(caller.calls), stopped, b.status(runID))
		}
		reason, _ := stopped[0]["reason"].(string)
		if !strings.Contains(reason, "spent 0.01 EUR of its 0.01 EUR budget") ||
			b.stepResult(runID, "again").Error != reason {
			t.Fatalf("the stated sentence is %q", reason)
		}
	})
}

func TestAC4AZeroBudgetRefusesTheFirstAIStep(t *testing.T) {
	inBubble(t, func(b *bench) {
		caller := &scripted{answers: map[string][]models.Answer{}}
		runID := runLive(b, caller, livePlan("0", aiSingle))
		if len(caller.calls) != 0 || b.status(runID) != store.RunFailed ||
			len(customOf(b.events(runID), events.NameBudgetStopped)) != 1 {
			t.Fatalf("calls %d, run %s", len(caller.calls), b.status(runID))
		}
	})
}

func TestAC5RunSpendIsTheSumOfEveryAttemptsCost(t *testing.T) {
	inBubble(t, func(b *bench) {
		bad := models.Answer{Outcome: models.OutcomeAnswered, Output: map[string]any{}, TokensIn: 10}
		caller := &scripted{answers: map[string][]models.Answer{
			haiku:  {bad, outcome(models.OutcomeRefused)},
			sonnet: {answered(map[string]any{answerKey: "a"}, 20)},
		}}
		runID := runLive(b, caller, livePlan("1", aiCheap))
		amounts := []float64{}
		for _, value := range customOf(b.events(runID), events.NameModelAttempt) {
			amounts = append(amounts, value["cost"].(*events.Cost).Money.Amount)
		}
		if len(amounts) != 3 || amounts[0] != 0.01 || amounts[1] != 0 || amounts[2] != 0.02 {
			t.Fatalf("attempt costs %v", amounts)
		}
		if total := costOf(b, runID); total != 0.03 {
			t.Fatalf("cost.updated carries %v, want 0.03", total)
		}
	})
}

func TestAC6OneAnswerMayCrossTheBudgetAndCountsInFull(t *testing.T) {
	inBubble(t, func(b *bench) {
		caller := &scripted{answers: map[string][]models.Answer{haiku: {
			answered(map[string]any{answerKey: "a"}, 30), answered(map[string]any{answerKey: "b"}, 10),
		}}}
		runID := runLive(b, caller, livePlan("0.01", aiSingle, aiSecond))
		if total := costOf(b, runID); total != 0.03 || len(caller.calls) != 1 {
			t.Fatalf("total %v after %d calls, want the one crossing answer counted in full", total, len(caller.calls))
		}
		if b.status(runID) != store.RunFailed {
			t.Fatalf("the run ended %s", b.status(runID))
		}
	})
}

func TestAC8AFallbackThatSpendsNoTokensRunsAndTheRunStillFails(t *testing.T) {
	inBubble(t, func(b *bench) {
		caller := &scripted{answers: map[string][]models.Answer{}}
		runID := runLive(b, caller, livePlan("0", aiFallen, afterCode))
		if len(b.stub.CallsTo(workertest.EndpointExecute, "type.template")) != 1 {
			t.Fatal("the zero-token fallback did not run")
		}
		if len(b.stub.CallsTo(workertest.EndpointExecute, "after")) != 0 || b.status(runID) != store.RunFailed {
			t.Fatalf("the run went on past its budget and ended %s", b.status(runID))
		}
		stopped := customOf(b.events(runID), events.NameBudgetStopped)
		if reason, _ := stopped[0]["reason"].(string); !strings.Contains(reason, "ends as failed") {
			t.Fatalf("the stated sentence is %q", reason)
		}
	})
}
