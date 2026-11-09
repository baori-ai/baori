package engine_test

import (
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

func runLive(b *bench, caller *scripted, text string) string {
	b.t.Helper()
	b.useModels(caller)
	runID := b.runToRest(decodePlan(b.t, text), map[string]any{})
	b.expectValidStream(runID)
	return runID
}

func outcomes(found []events.Event) []string {
	names := []string{}
	for _, value := range customOf(found, events.NameModelAttempt) {
		names = append(names, value["outcome"].(string))
	}
	return names
}

func TestAC9WhenTheFirstModelStaysTransientTheSecondAnswers(t *testing.T) {
	inBubble(t, func(b *bench) {
		caller := &scripted{answers: map[string][]models.Answer{
			haiku:  {outcome(models.OutcomeTransient), outcome(models.OutcomeTransient)},
			sonnet: {answered(map[string]any{answerKey: "a"}, 10)},
		}}
		runID := runLive(b, caller, livePlan("1", aiCheap))
		if got := strings.Join(caller.models(), ","); got != "haiku,haiku,sonnet" {
			t.Fatalf("called %s", got)
		}
		if got := strings.Join(outcomes(b.events(runID)), ","); got != "transient,transient,answered" {
			t.Fatalf("model.attempt outcomes %s", got)
		}
		if b.status(runID) != store.RunCompleted || b.stepResult(runID, "type").Output == nil {
			t.Fatalf("the run ended %s", b.status(runID))
		}
		if caller.calls[0].Prompt != "Classify the ticket." || caller.calls[0].MaxTokens != 100 {
			t.Fatalf("the call carried %+v", caller.calls[0])
		}
	})
}

func TestAC10ASchemaInvalidAnswerIsAskedOnceAgainQuotingOnlyTheErrorThenFallsBack(t *testing.T) {
	inBubble(t, func(b *bench) {
		bad := models.Answer{Outcome: models.OutcomeAnswered, Output: map[string]any{"kind": 1}, TokensIn: 10}
		caller := &scripted{answers: map[string][]models.Answer{haiku: {bad, bad}}}
		runID := runLive(b, caller, livePlan("1", aiFallen))
		if got := strings.Join(outcomes(b.events(runID)), ","); got != "invalid,invalid" {
			t.Fatalf("model.attempt outcomes %s", got)
		}
		quote := caller.calls[1].Quote
		if caller.calls[0].Quote != "" || quote == "" || strings.Contains(quote, "does not match the schema") {
			t.Fatalf("the retry quoted %q", quote)
		}
		if len(customOf(b.events(runID), events.NameFallbackUsed)) != 1 ||
			len(b.stub.CallsTo(workertest.EndpointExecute, "type.template")) != 1 {
			t.Fatal("the step's fallback did not run")
		}
	})
}

func TestAC11ARefusalIsNeverRetriedOnTheSameModelAndTheListEndsInTheFallback(t *testing.T) {
	inBubble(t, func(b *bench) {
		caller := &scripted{answers: map[string][]models.Answer{
			haiku: {outcome(models.OutcomeRefused)}, sonnet: {outcome(models.OutcomeRefused)},
		}}
		fallen := strings.Replace(aiFallen, `"model":"single"`, `"model":"cheap"`, 1)
		runID := runLive(b, caller, livePlan("1", fallen))
		if got := strings.Join(outcomes(b.events(runID)), ","); got != "refused,refused" {
			t.Fatalf("model.attempt outcomes %s", got)
		}
		if got := strings.Join(caller.models(), ","); got != "haiku,sonnet" {
			t.Fatalf("called %s", got)
		}
		if len(b.stub.CallsTo(workertest.EndpointExecute, "type.template")) != 1 {
			t.Fatal("the fallback did not run once the list was spent")
		}
	})
}

func TestAC12A429WaitsItsCappedRetryAfterBeforeTheNextAttempt(t *testing.T) {
	inBubble(t, func(b *bench) {
		limited := outcome(models.OutcomeTransient)
		limited.RetryAfter = 90 * time.Second
		caller := &scripted{answers: map[string][]models.Answer{
			haiku: {limited, answered(map[string]any{answerKey: "a"}, 1)},
		}}
		runID := runLive(b, caller, livePlan("1", aiSingle))
		if waited := caller.at[1].Sub(caller.at[0]); waited != 30*time.Second {
			t.Fatalf("waited %v, want the 30s cap", waited)
		}
		if b.status(runID) != store.RunCompleted {
			t.Fatalf("the run ended %s", b.status(runID))
		}
	})
}

func TestAC12TheBudgetIsCheckedBeforeEveryAttemptOfAStep(t *testing.T) {
	inBubble(t, func(b *bench) {
		bad := models.Answer{Outcome: models.OutcomeAnswered, Output: map[string]any{}, TokensIn: 10}
		caller := &scripted{answers: map[string][]models.Answer{haiku: {bad, bad}}}
		runID := runLive(b, caller, livePlan("0.01", aiSingle))
		if len(caller.calls) != 1 || len(customOf(b.events(runID), events.NameBudgetStopped)) != 1 {
			t.Fatalf("made %d calls, the retry must meet the spent budget first", len(caller.calls))
		}
	})
}

func TestAC14AnUngrantedModelConnectionIsRefusedAsAnEvent(t *testing.T) {
	inBubble(t, func(b *bench) {
		caller := &scripted{answers: map[string][]models.Answer{haiku: {answered(map[string]any{answerKey: "x"}, 1)}}}
		text := strings.Replace(livePlan("1", aiSingle), `"connections":["anthropic:read"],`, "", 1)
		runID := runLive(b, caller, text)
		blocked := customOf(b.events(runID), events.NameGuardBlocked)
		if len(caller.calls) != 0 || len(blocked) != 1 || b.status(runID) != store.RunFailed {
			t.Fatalf("calls %d, blocked %v, run %s", len(caller.calls), blocked, b.status(runID))
		}
		if reason, _ := blocked[0]["reason"].(string); !strings.Contains(reason, "anthropic:read") {
			t.Fatalf("the refusal says %q", reason)
		}
	})
}

func TestAC7ACallPastItsLimitCountsItsMostPossibleCostAsAnEstimate(t *testing.T) {
	inBubble(t, func(b *bench) {
		caller := &scripted{answers: map[string][]models.Answer{}}
		runID := runLive(b, caller, livePlan("100", aiFallen))
		attempts := customOf(b.events(runID), events.NameModelAttempt)
		if len(attempts) != 2 {
			t.Fatalf("attempts %v", attempts)
		}
		for _, value := range attempts {
			cost := value["cost"].(*events.Cost)
			if value["outcome"] != models.OutcomeTimeout || value["estimate"] != true || cost.TokensOut != 100 ||
				cost.TokensIn == 0 {
				t.Fatalf("attempt %v %+v", value, cost)
			}
		}
		if len(b.stub.CallsTo(workertest.EndpointExecute, "type.template")) != 1 {
			t.Fatal("the step did not move on to its fallback")
		}
	})
}
