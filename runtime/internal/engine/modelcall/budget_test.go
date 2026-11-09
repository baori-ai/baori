package modelcall_test

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

func TestAC4ARunOneCentBelowItsBudgetRunsTheNextAIStep(t *testing.T) {
	caller := &scripted{answers: map[string][]models.Answer{haiku: {answered(map[string]any{answerKey: "b"}, 10)}}}
	res := run(t, caller, stepOf(single, 0.02), &host{spent: spentOf(0.01)})
	if len(caller.calls) != 1 || res.Status != events.StatusDone {
		t.Fatalf("calls %d, step %+v", len(caller.calls), res)
	}
}

func TestAC4SpendEqualToTheBudgetRefusesTheNextAIStepAndFailsTheRun(t *testing.T) {
	caller := &scripted{answers: map[string][]models.Answer{haiku: {answered(map[string]any{answerKey: "b"}, 10)}}}
	h := &host{spent: spentOf(0.01)}
	res := run(t, caller, stepOf(single, 0.01), h)
	stopped := h.named(events.NameBudgetStopped)
	if len(caller.calls) != 0 || len(stopped) != 1 || res.Status != events.StatusFailed {
		t.Fatalf("calls %d, stopped %v, step %+v", len(caller.calls), stopped, res)
	}
	reason, _ := stopped[0]["reason"].(string)
	if !strings.Contains(reason, "spent 0.01 EUR of its 0.01 EUR budget") || res.Error != reason ||
		!strings.Contains(reason, "the run ends as failed") || h.stopped[0] != reason {
		t.Fatalf("the stated sentence is %q", reason)
	}
}

func TestAC4AZeroBudgetRefusesTheFirstAIStep(t *testing.T) {
	caller := &scripted{answers: map[string][]models.Answer{}}
	h := &host{}
	res := run(t, caller, stepOf(single, 0), h)
	if len(caller.calls) != 0 || res.Status != events.StatusFailed || len(h.named(events.NameBudgetStopped)) != 1 {
		t.Fatalf("calls %d, step %+v", len(caller.calls), res)
	}
}

func TestAC4ATokenBudgetIsReachedByTokensInAndOut(t *testing.T) {
	step := stepOf(single, 1)
	step.Budget = &plan.Envelope{Tokens: 10}
	h := &host{}
	h.spent.Add(&events.Cost{TokensIn: 6, TokensOut: 4})
	res := run(t, &scripted{}, step, h)
	if !strings.Contains(res.Error, "used 10 of its 10 token budget") {
		t.Fatalf("the step ended %+v", res)
	}
}

func TestAC5RunSpendIsTheSumOfEveryAttemptsCost(t *testing.T) {
	bad := models.Answer{Outcome: models.OutcomeAnswered, Output: map[string]any{}, TokensIn: 10}
	caller := &scripted{answers: map[string][]models.Answer{
		haiku:  {bad, outcome(models.OutcomeRefused)},
		sonnet: {answered(map[string]any{answerKey: "a"}, 20)},
	}}
	h := &host{}
	res := run(t, caller, stepOf(cheap, 1), h)
	amounts := []float64{}
	for _, value := range h.named(events.NameModelAttempt) {
		amounts = append(amounts, value["cost"].(*events.Cost).Money.Amount)
	}
	if len(amounts) != 3 || amounts[0] != 0.01 || amounts[1] != 0 || amounts[2] != 0.02 {
		t.Fatalf("attempt costs %v", amounts)
	}
	if res.Cost.Money.Amount != 0.03 {
		t.Fatalf("the step carries %v, want 0.03", res.Cost.Money.Amount)
	}
}

func TestAC6OneAnswerMayCrossTheBudgetAndCountsInFull(t *testing.T) {
	caller := &scripted{answers: map[string][]models.Answer{haiku: {answered(map[string]any{answerKey: "a"}, 30)}}}
	res := run(t, caller, stepOf(single, 0.01), &host{})
	if res.Status != events.StatusDone || res.Cost.Money.Amount != 0.03 {
		t.Fatalf("the crossing answer must count in full, the step ended %+v", res)
	}
}
