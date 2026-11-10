package modelcall_test

import (
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/models"
)

func TestAC9WhenTheFirstModelStaysTransientTheSecondAnswers(t *testing.T) {
	caller := &scripted{answers: map[string][]models.Answer{
		haiku:  {outcome(models.OutcomeTransient), outcome(models.OutcomeTransient)},
		sonnet: {answered(map[string]any{answerKey: "a"}, 10)},
	}}
	h := &host{}
	res := run(t, caller, stepOf(cheap, 1), h)
	if got := strings.Join(caller.models(), ","); got != "haiku,haiku,sonnet" {
		t.Fatalf("called %s", got)
	}
	if got := strings.Join(h.outcomes(), ","); got != "transient,transient,answered" {
		t.Fatalf("model.attempt outcomes %s", got)
	}
	if res.Status != events.StatusDone || res.Output == nil || res.Attempt != 3 {
		t.Fatalf("the step ended %+v", res)
	}
	if caller.calls[0].Prompt != "Classify the ticket." || caller.calls[0].MaxTokens != 100 {
		t.Fatalf("the call carried %+v", caller.calls[0])
	}
}

func TestAC10ASchemaInvalidAnswerIsAskedOnceAgainQuotingOnlyTheErrorThenFallsBack(t *testing.T) {
	bad := models.Answer{Outcome: models.OutcomeAnswered, Output: map[string]any{"kind": 1}, TokensIn: 10}
	caller := &scripted{answers: map[string][]models.Answer{haiku: {bad, bad}}}
	h := &host{}
	res := run(t, caller, stepOf(single, 1), h)
	if got := strings.Join(h.outcomes(), ","); got != "invalid,invalid" {
		t.Fatalf("model.attempt outcomes %s", got)
	}
	if caller.calls[0].Quote != "" || caller.calls[1].Quote != "the output needs a string under type" {
		t.Fatalf("the retry quoted %q", caller.calls[1].Quote)
	}
	if res.Status != events.StatusFailed || res.Output != nil {
		t.Fatalf("the step must fail so its fallback runs, it ended %+v", res)
	}
}

func TestAC11ARefusalIsNeverRetriedOnTheSameModelAndTheListEndsInTheFallback(t *testing.T) {
	caller := &scripted{answers: map[string][]models.Answer{
		haiku: {outcome(models.OutcomeRefused)}, sonnet: {outcome(models.OutcomeRefused)},
	}}
	h := &host{}
	res := run(t, caller, stepOf(cheap, 1), h)
	if got := strings.Join(h.outcomes(), ","); got != "refused,refused" {
		t.Fatalf("model.attempt outcomes %s", got)
	}
	if got := strings.Join(caller.models(), ","); got != "haiku,sonnet" {
		t.Fatalf("called %s", got)
	}
	if res.Status != events.StatusFailed || !strings.Contains(res.Error, "the last as refused") {
		t.Fatalf("the step must fail once the list is spent, it ended %+v", res)
	}
}

func TestAC12A429WaitsItsCappedRetryAfterBeforeTheNextAttempt(t *testing.T) {
	limited := outcome(models.OutcomeTransient)
	limited.RetryAfter = 90 * time.Second
	caller := &scripted{answers: map[string][]models.Answer{
		haiku: {limited, answered(map[string]any{answerKey: "a"}, 1)},
	}}
	res := run(t, caller, stepOf(single, 1), &host{})
	if waited := caller.at[1].Sub(caller.at[0]); waited != 30*time.Second {
		t.Fatalf("waited %v, want the 30s cap", waited)
	}
	if res.Status != events.StatusDone {
		t.Fatalf("the step ended %+v", res)
	}
}

func TestAC12TheBudgetIsCheckedBeforeEveryAttemptOfAStep(t *testing.T) {
	bad := models.Answer{Outcome: models.OutcomeAnswered, Output: map[string]any{}, TokensIn: 10}
	caller := &scripted{answers: map[string][]models.Answer{haiku: {bad, bad}}}
	h := &host{}
	res := run(t, caller, stepOf(single, 0.01), h)
	if len(caller.calls) != 1 || len(h.named(events.NameBudgetStopped)) != 1 || res.Status != events.StatusFailed {
		t.Fatalf("made %d calls, the retry must meet the spent budget first", len(caller.calls))
	}
}

func TestAC14AnUngrantedModelConnectionIsRefusedAsAnEvent(t *testing.T) {
	caller := &scripted{answers: map[string][]models.Answer{haiku: {answered(map[string]any{answerKey: "x"}, 1)}}}
	step := stepOf(single, 1)
	step.Connections = nil
	h := &host{}
	res := run(t, caller, step, h)
	blocked := h.named(events.NameGuardBlocked)
	if len(caller.calls) != 0 || len(blocked) != 1 || res.Status != events.StatusFailed {
		t.Fatalf("calls %d, blocked %v, step %+v", len(caller.calls), blocked, res)
	}
	if reason, _ := blocked[0]["reason"].(string); !strings.Contains(reason, granted) ||
		!strings.Contains(res.Error, "not granted") {
		t.Fatalf("the refusal says %q, the step %q", reason, res.Error)
	}
}

func TestAC7ACallPastItsLimitCountsItsMostPossibleCostAsAnEstimate(t *testing.T) {
	caller := &scripted{answers: map[string][]models.Answer{}}
	h := &host{}
	res := run(t, caller, stepOf(single, 100), h)
	attempts := h.named(events.NameModelAttempt)
	if len(attempts) != 2 {
		t.Fatalf("attempts %v", attempts)
	}
	for _, value := range attempts {
		cost := value["cost"].(*events.Cost)
		if value["outcome"] != models.OutcomeTimeout || value["estimate"] != true || cost.TokensOut != 100 ||
			cost.TokensIn <= models.ToolOverhead {
			t.Fatalf("attempt %v %+v", value, cost)
		}
	}
	if res.Status != events.StatusFailed || res.Cost.TokensOut != 200 {
		t.Fatalf("the step must fail with both estimates on it, it ended %+v", res)
	}
}

func TestAModelNameTheModelsFileDoesNotListFailsTheStep(t *testing.T) {
	res := run(t, &scripted{}, stepOf("missing", 1), &host{})
	if res.Status != events.StatusFailed || !strings.Contains(res.Error, "run baori build") {
		t.Fatalf("the step ended %+v", res)
	}
	if res.Attempt != 1 {
		t.Fatalf("attempt %d", res.Attempt)
	}
}
