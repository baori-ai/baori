package engine_test

import (
	"context"
	"strings"
	"testing"
	"testing/synctest"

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
		runID := runLive(b, caller, livePlan("10", aiSingle, aiSecond))
		if len(caller.calls) != 2 || b.status(runID) != store.RunCompleted {
			t.Fatalf("calls %d, run %s", len(caller.calls), b.status(runID))
		}
	})
}

func TestAC4SpendEqualToTheBudgetRefusesTheNextAIStepAndFailsTheRun(t *testing.T) {
	inBubble(t, func(b *bench) {
		caller := &scripted{answers: map[string][]models.Answer{haiku: {
			answered(map[string]any{answerKey: "a"}, 2000), answered(map[string]any{answerKey: "b"}, 10),
		}}}
		runID := runLive(b, caller, livePlan("2", aiSingle, aiSecond))
		stopped := customOf(b.events(runID), events.NameBudgetStopped)
		if len(caller.calls) != 1 || len(stopped) != 1 || b.status(runID) != store.RunFailed {
			t.Fatalf("calls %d, stopped %v, run %s", len(caller.calls), stopped, b.status(runID))
		}
		reason, _ := stopped[0]["reason"].(string)
		if !strings.Contains(reason, "spent 2 EUR of its 2 EUR budget") ||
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
		runID := runLive(b, caller, livePlan("10", aiCheap))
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

// Proves AC-4.
func TestAC4ACallWhoseWorstCaseDoesNotFitIsRefusedAndNothingIsSpent(t *testing.T) {
	inBubble(t, func(b *bench) {
		caller := &scripted{answers: map[string][]models.Answer{haiku: {answered(map[string]any{answerKey: "a"}, 30)}}}
		runID := runLive(b, caller, livePlan("0.5", aiSingle))
		if total := costOf(b, runID); total != 0 || len(caller.calls) != 0 || b.status(runID) != store.RunFailed {
			t.Fatalf("total %v after %d calls, run %s", total, len(caller.calls), b.status(runID))
		}
	})
}

// barrier holds every call until the test lets it go.
type barrier struct {
	scripted
	release chan struct{}
}

func (g *barrier) Call(ctx context.Context, req models.Request) models.Answer {
	answer := g.scripted.Call(ctx, req)
	<-g.release
	return answer
}

// Proves AC-2.
func TestAC2TwoParallelAIStepsCannotBothPassOnTheSameRemainingBudget(t *testing.T) {
	inBubble(t, func(b *bench) {
		gate := &barrier{release: make(chan struct{}), scripted: scripted{answers: map[string][]models.Answer{haiku: {
			answered(map[string]any{answerKey: "a"}, 10), answered(map[string]any{answerKey: "b"}, 10),
		}}}}
		b.useModels(gate)
		both := `{"id":"both","kind":"parallel","steps":[` + aiSingle + `,` + aiSecond + `]}`
		runID := b.start(decodePlan(t, livePlan("2", both)), map[string]any{})
		synctest.Wait()
		gate.mu.Lock()
		calls := len(gate.calls)
		gate.mu.Unlock()
		if calls != 1 {
			t.Fatalf("made %d calls on a budget that holds one worst case", calls)
		}
		close(gate.release)
		b.engine.Wait()
		if len(customOf(b.events(runID), events.NameBudgetStopped)) != 1 || b.status(runID) != store.RunFailed {
			t.Fatalf("the refused sibling did not take the at-budget path, run %s", b.status(runID))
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
