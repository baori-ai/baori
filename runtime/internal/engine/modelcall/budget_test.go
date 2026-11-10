package modelcall_test

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/ledger"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

const schemaError = "the output needs a string under type"

func TestAC4ARunOneCentBelowItsBudgetRunsTheNextAIStep(t *testing.T) {
	caller := &scripted{answers: map[string][]models.Answer{haiku: {answered(map[string]any{answerKey: "b"}, 10)}}}
	res := run(t, caller, stepOf(single), budgeted(10, 0.01))
	if len(caller.calls) != 1 || res.Status != events.StatusDone {
		t.Fatalf("calls %d, step %+v", len(caller.calls), res)
	}
}

func TestAC4SpendEqualToTheBudgetRefusesTheNextAIStepAndFailsTheRun(t *testing.T) {
	caller := &scripted{answers: map[string][]models.Answer{haiku: {answered(map[string]any{answerKey: "b"}, 10)}}}
	h := budgeted(0.01, 0.01)
	res := run(t, caller, stepOf(single), h)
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
	h := budgeted(0, 0)
	res := run(t, caller, stepOf(single), h)
	if len(caller.calls) != 0 || res.Status != events.StatusFailed || len(h.named(events.NameBudgetStopped)) != 1 {
		t.Fatalf("calls %d, step %+v", len(caller.calls), res)
	}
}

func TestAC4ATokenBudgetIsReachedByTokensInAndOut(t *testing.T) {
	h := &host{ledger: ledger.New(nil, ledger.Limit{Name: ledger.EnvelopeRun, Envelope: &plan.Envelope{Tokens: 10}})}
	h.ledger.Count("before", &events.Cost{TokensIn: 6, TokensOut: 4})
	res := run(t, &scripted{}, stepOf(single), h)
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
	h := budgeted(10, 0)
	res := run(t, caller, stepOf(cheap), h)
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

// Proves AC-3.
func TestAC3ARemainderExactlyEqualToTheReservationPasses(t *testing.T) {
	caller := &scripted{answers: map[string][]models.Answer{haiku: {answered(map[string]any{answerKey: "a"}, 10)}}}
	res := run(t, caller, stepOf(single), budgeted(worstOf("")+0.01, 0.01))
	if len(caller.calls) != 1 || res.Status != events.StatusDone {
		t.Fatalf("calls %d, step %+v", len(caller.calls), res)
	}
}

// Proves AC-3.
func TestAC3ARemainderOneCentShortOfTheReservationIsRefused(t *testing.T) {
	caller := &scripted{answers: map[string][]models.Answer{haiku: {answered(map[string]any{answerKey: "a"}, 10)}}}
	h := budgeted(worstOf(""), 0.01)
	res := run(t, caller, stepOf(single), h)
	if len(caller.calls) != 0 || res.Status != events.StatusFailed || len(h.named(events.NameBudgetStopped)) != 1 {
		t.Fatalf("calls %d, step %+v", len(caller.calls), res)
	}
	if !strings.Contains(res.Error, "could cost up to") || !strings.Contains(res.Error, "left of its") {
		t.Fatalf("the stated sentence is %q", res.Error)
	}
}

// Proves AC-3.
func TestAC3ATokenRemainderOneTokenShortOfTheReservationIsRefused(t *testing.T) {
	worst := worstTokens()
	fits := &host{ledger: ledger.New(nil, ledger.Limit{Name: ledger.EnvelopeRun, Envelope: &plan.Envelope{Tokens: worst}})}
	short := &host{ledger: ledger.New(nil, ledger.Limit{
		Name: ledger.EnvelopeRun, Envelope: &plan.Envelope{Tokens: worst - 1},
	})}
	answer := answered(map[string]any{answerKey: "a"}, 10)
	first := &scripted{answers: map[string][]models.Answer{haiku: {answer}}}
	second := &scripted{answers: map[string][]models.Answer{haiku: {answer}}}
	if res := run(t, first, stepOf(single), fits); res.Status != events.StatusDone {
		t.Fatalf("a token budget equal to the reservation refused the call: %+v", res)
	}
	if res := run(t, second, stepOf(single), short); len(second.calls) != 0 ||
		!strings.Contains(res.Error, "token budget") {
		t.Fatalf("one token short sent the call: %+v", res)
	}
}

// Proves AC-4.
func TestAC4ACallWhoseWorstCaseDoesNotFitIsRefusedEvenIfItsAnswerWouldHave(t *testing.T) {
	caller := &scripted{answers: map[string][]models.Answer{haiku: {answered(map[string]any{answerKey: "a"}, 30)}}}
	h := budgeted(0.5, 0)
	res := run(t, caller, stepOf(single), h)
	if len(caller.calls) != 0 || res.Status != events.StatusFailed || h.ledger.Spent() != nil {
		t.Fatalf("calls %d, step %+v", len(caller.calls), res)
	}
}

// Proves AC-5.
func TestAC5ASucceededCallSettlesAtItsReportedCostWithNothingLeftOpen(t *testing.T) {
	caller := &scripted{answers: map[string][]models.Answer{haiku: {answered(map[string]any{answerKey: "a"}, 10)}}}
	h := budgeted(10, 0)
	res := run(t, caller, stepOf(single), h)
	if h.ledger.Open() != 0 || len(h.settled) != 1 {
		t.Fatalf("open %d, settled %v", h.ledger.Open(), h.settled)
	}
	h.ledger.Count("type", res.Cost)
	if spent := h.ledger.Spent(); spent.Money.Amount != 0.01 {
		t.Fatalf("the ledger holds %+v", spent.Money)
	}
}

// Proves AC-6.
func TestAC6AProviderErrorWithNoBilledUsageReleasesItsReservation(t *testing.T) {
	caller := &scripted{answers: map[string][]models.Answer{haiku: {outcome(models.OutcomeRefused)}}}
	h := budgeted(10, 0)
	res := run(t, caller, stepOf(single), h)
	if h.ledger.Open() != 0 || res.Cost != nil && res.Cost.Money.Amount != 0 {
		t.Fatalf("open %d, step %+v", h.ledger.Open(), res)
	}
	if refusal := h.ledger.Reserve("next", "next", &events.Cost{Money: &plan.Money{Amount: 10, Currency: currency}},
		nil); refusal != nil {
		t.Fatal("the released reservation still holds part of the budget")
	}
}

// Proves AC-7.
func TestAC7ATimedOutCallSettlesAtItsMaxCostAsAnEstimate(t *testing.T) {
	caller := &scripted{answers: map[string][]models.Answer{}}
	h := budgeted(100, 0)
	res := run(t, caller, stepOf(single), h)
	attempts := h.named(events.NameModelAttempt)
	if h.ledger.Open() != 0 || len(attempts) != 2 || attempts[0]["estimate"] != true {
		t.Fatalf("open %d, attempts %v", h.ledger.Open(), attempts)
	}
	if cost := attempts[0]["cost"].(*events.Cost); cost.Money.Amount != worstOf("") || res.Cost.TokensOut != 200 {
		t.Fatalf("the estimate is %+v, want the reservation %v", cost.Money, worstOf(""))
	}
}

// Proves AC-8.
func TestAC8ARetryReservesAgainUnderAFreshAttemptIDAndCountsEachAttemptOnce(t *testing.T) {
	bad := models.Answer{Outcome: models.OutcomeAnswered, Output: map[string]any{}, TokensIn: 10}
	caller := &scripted{answers: map[string][]models.Answer{haiku: {bad, answered(map[string]any{answerKey: "a"}, 20)}}}
	h := budgeted(10, 0)
	res := run(t, caller, stepOf(single), h)
	if len(h.settled) != 2 || h.settled[0] == h.settled[1] || h.ledger.Open() != 0 {
		t.Fatalf("settled %v, open %d", h.settled, h.ledger.Open())
	}
	if res.Cost.Money.Amount != 0.03 || !strings.Contains(caller.calls[1].Quote, schemaError) {
		t.Fatalf("the step carries %+v", res.Cost.Money)
	}
}

// Proves AC-19.
func TestAC19AnAgentThatParksWaitsAtItsBudgetWithNoFallback(t *testing.T) {
	caller := &scripted{answers: map[string][]models.Answer{haiku: {answered(map[string]any{answerKey: "a"}, 10)}}}
	h := budgeted(0.5, 0)
	h.parks = true
	res := run(t, caller, stepOf(single), h)
	if res.Status != events.StatusWaiting || !res.NoFallback || res.Parked != ledger.EnvelopeRun ||
		len(caller.calls) != 0 || len(h.named(events.NameBudgetStopped)) != 0 {
		t.Fatalf("calls %d, step %+v", len(caller.calls), res)
	}
	if !strings.Contains(res.Error, "the run waits for a person to raise the limit or stop it") {
		t.Fatalf("the stated sentence is %q", res.Error)
	}
}
