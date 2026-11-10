package engine_test

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/spend"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	thirdCode = `{"id":"third","kind":"code"}`
	thirdFall = `{"id":"third","kind":"code","orUse":{"id":"spare","kind":"code"}}`
	okStep    = `{"id":"ok","kind":"approval","approvers":["lead"],"count":1,"within":"2d",` +
		`"otherwise":{"action":"stop","reason":"no approval"}}`
)

// budgetPlan grants the anthropic connection and sets the run and month envelopes as JSON.
func budgetPlan(run, month string, steps ...string) string {
	budget := `"run":` + run
	if month != "" {
		budget += `,"month":` + month
	}
	return `{"plan":1,"agent":"demo","version":"1.0.0","connections":["anthropic:read"],"budget":{` + budget +
		`},"steps":[` + strings.Join(steps, ",") + `]}`
}

func stoppedReason(b *bench, runID string) string {
	b.t.Helper()
	stopped := customOf(b.events(runID), events.NameBudgetStopped)
	if len(stopped) != 1 {
		b.t.Fatalf("budget.stopped %d times", len(stopped))
	}
	reason, _ := stopped[0]["reason"].(string)
	return reason
}

func twoAnswers() *scripted {
	bad := models.Answer{Outcome: models.OutcomeAnswered, Output: map[string]any{}, TokensIn: 10}
	return &scripted{answers: map[string][]models.Answer{haiku: {
		bad, answered(map[string]any{answerKey: "a"}, 10), answered(map[string]any{answerKey: "b"}, 10),
	}}}
}

// Proves AC-16.
func TestAC16ARetryIsNotAnotherStepAndStepThreeOfTwoEndsTheRun(t *testing.T) {
	inBubble(t, func(b *bench) {
		caller := twoAnswers()
		runID := runLive(b, caller, budgetPlan(`{"money":{"amount":10,"currency":"EUR"},"steps":2}`, "",
			aiSingle, aiSecond, thirdCode))
		if len(caller.calls) != 3 || b.status(runID) != store.RunFailed {
			t.Fatalf("calls %d, run %s", len(caller.calls), b.status(runID))
		}
		if reason := stoppedReason(b, runID); !strings.Contains(reason, "taken 2 of its 2 steps") ||
			!strings.Contains(reason, "step third goes no further") {
			t.Fatalf("the stated sentence is %q", reason)
		}
		if len(b.stub.CallsTo(workertest.EndpointExecute, "third")) != 0 {
			t.Fatal("the third step ran past the steps limit")
		}
	})
}

// Proves AC-16.
func TestAC16AtTheStepsLimitTheStepsFallbackTakesOver(t *testing.T) {
	inBubble(t, func(b *bench) {
		runID := runLive(b, twoAnswers(), budgetPlan(`{"money":{"amount":10,"currency":"EUR"},"steps":2}`, "",
			aiSingle, aiSecond, thirdFall))
		if len(b.stub.CallsTo(workertest.EndpointExecute, "third.spare")) != 1 || b.status(runID) != store.RunFailed {
			t.Fatalf("the fallback did not take over, run %s", b.status(runID))
		}
	})
}

// Proves AC-17.
func TestAC17TheTimeBudgetCutsACallOffAndDoesNotCountAnApprovalWait(t *testing.T) {
	inBubble(t, func(b *bench) {
		caller := &scripted{answers: map[string][]models.Answer{}}
		b.useModels(caller)
		runID := b.runToRest(decodePlan(t, budgetPlan(`{"money":{"amount":10,"currency":"EUR"},"time":"2m"}`, "",
			okStep, aiSingle)), map[string]any{})
		time.Sleep(time.Hour)
		b.answer(pendingApproval(b).ID, approveWith(nil))
		attempts := customOf(b.events(runID), events.NameModelAttempt)
		if len(caller.calls) != 1 || len(attempts) != 1 || attempts[0]["estimate"] != true ||
			attempts[0]["outcome"] != models.OutcomeTimeout {
			t.Fatalf("calls %d, attempts %v", len(caller.calls), attempts)
		}
		if reason := stoppedReason(b, runID); !strings.Contains(reason, "run for 2m1s of its 2m0s") {
			t.Fatalf("the stated sentence is %q", reason)
		}
		if b.status(runID) != store.RunFailed {
			t.Fatalf("the run ended %s", b.status(runID))
		}
	})
}

func monthPlan(month string, steps ...string) string {
	return budgetPlan(`{"money":{"amount":10,"currency":"EUR"}}`, month, steps...)
}

// Proves AC-14.
func TestAC14AnAgentWhoseMonthIsSpentIsRefusedBeforeAnyStep(t *testing.T) {
	inBubble(t, func(b *bench) {
		record := spend.NewMemory()
		_ = record.Append(store.SpendEntry{
			Kind: store.SpendSettle, Agent: "demo", Month: store.MonthOf(time.Now()), Call: "earlier",
			Cost: &events.Cost{Money: &plan.Money{Amount: 3, Currency: fakeEUR}},
		})
		caller := &scripted{answers: map[string][]models.Answer{haiku: {answered(map[string]any{answerKey: "a"}, 1)}}}
		b.useSpend(caller, record)
		runID := b.runToRest(decodePlan(t, monthPlan(`{"money":{"amount":3,"currency":"EUR"}}`, afterCode, aiSingle)),
			map[string]any{})
		if len(caller.calls) != 0 || len(b.stub.CallsTo(workertest.EndpointExecute, "after")) != 0 ||
			b.status(runID) != store.RunFailed {
			t.Fatalf("calls %d, run %s", len(caller.calls), b.status(runID))
		}
		if reason := stoppedReason(b, runID); !strings.Contains(reason, "the month budget of demo refuses the run "+
			"before any step: the agent has spent 3 EUR of its 3 EUR budget") {
			t.Fatalf("the stated sentence is %q", reason)
		}
	})
}

// Proves AC-13.
func TestAC13AnUnreadableSpendRecordRefusesTheRunAsBudgetReached(t *testing.T) {
	inBubble(t, func(b *bench) {
		path := filepath.Join(t.TempDir(), "spend.jsonl")
		if err := os.WriteFile(path, []byte(`{"format":9,"kind":"step","agent":"demo","month":"2026-11",`+
			`"at":"2026-11-01T00:00:00Z"}`+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		record, err := spend.Open(path, time.Now(), slog.New(slog.DiscardHandler))
		if err != nil {
			t.Fatal(err)
		}
		caller := &scripted{}
		b.useSpend(caller, record)
		runID := b.runToRest(decodePlan(t, monthPlan(`{"money":{"amount":3,"currency":"EUR"}}`, aiSingle)),
			map[string]any{})
		if reason := stoppedReason(b, runID); len(caller.calls) != 0 || !strings.Contains(reason, "month budget") ||
			!strings.Contains(reason, "no readable spend record") {
			t.Fatalf("calls %d, the stated sentence is %q", len(caller.calls), reason)
		}
	})
}

// Proves AC-10.
func TestAC10MonthSpendCarriesIntoTheNextRunAndRefusesItOnceSpent(t *testing.T) {
	inBubble(t, func(b *bench) {
		record := spend.NewMemory()
		caller := &scripted{answers: map[string][]models.Answer{haiku: {answered(map[string]any{answerKey: "a"}, 2000)}}}
		b.useSpend(caller, record)
		month := monthPlan(`{"money":{"amount":2,"currency":"EUR"},"steps":5}`, aiSingle)
		first := b.runToRest(decodePlan(t, month), map[string]any{})
		total, err := record.Month("demo", store.MonthOf(time.Now()))
		if err != nil || b.status(first) != store.RunCompleted || total.Cost.Money.Amount != 2 || total.Steps != 1 {
			t.Fatalf("first run %s, month %+v %v", b.status(first), total, err)
		}
		second := b.runToRest(decodePlan(t, month), map[string]any{})
		if b.status(second) != store.RunFailed || !strings.Contains(stoppedReason(b, second), "month budget") {
			t.Fatalf("the second run ended %s", b.status(second))
		}
	})
}

func TestTheMonthStepsLimitCountsTheStepsOfEarlierRuns(t *testing.T) {
	inBubble(t, func(b *bench) {
		record := spend.NewMemory()
		b.useSpend(&scripted{}, record)
		month := monthPlan(`{"money":{"amount":2,"currency":"EUR"},"steps":1}`, afterCode, thirdCode)
		runID := b.runToRest(decodePlan(t, month), map[string]any{})
		if reason := stoppedReason(b, runID); !strings.Contains(reason, "the agent's month has taken 1 of its 1 steps") {
			t.Fatalf("the stated sentence is %q", reason)
		}
	})
}
