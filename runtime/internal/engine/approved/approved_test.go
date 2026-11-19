package approved_test

import (
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/approved"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const (
	amount  = "amount"
	tooSlow = "too slow"
)

func TestAC22AnApprovedStepGivesTheAgreedValuesWhoApprovedAndTheLastComment(t *testing.T) {
	approval := &store.Approval{
		Shows:   map[string]any{amount: 140.0, "note": "x"},
		Agreed:  map[string]any{amount: 120.0},
		Answers: []store.Answer{{By: "sara", Comment: "lower"}, {By: "nadia"}},
	}
	out := approved.Output(approval)
	if out[amount] != 120.0 || out["note"] != "x" || out["approved"] != true || out["comment"] != "lower" {
		t.Fatalf("output %v", out)
	}
	if by, _ := out["by"].([]any); len(by) != 2 || by[1] != "nadia" {
		t.Fatalf("by %v", out["by"])
	}
}

func TestAC22TheBoundWriteTakesTheAgreedChangeUnderItsOperation(t *testing.T) {
	approval := &store.Approval{Agreed: map[string]any{amount: 120.0}}
	bound := &store.Binding{Path: "pay", OperationID: "op_1", Input: map[string]any{amount: 140.0}}
	again, err := approved.Rebound(bound, approval.Agreed, approval)
	if err != nil || again.Input[amount] != 120.0 || again.OperationID != "op_1" || again.Digest == "" {
		t.Fatalf("rebound %+v (%v)", again, err)
	}
	if _, err := approved.Rebound(&store.Binding{Input: map[string]any{"bad": func() {}}}, nil, approval); err == nil {
		t.Fatal("an input that cannot be digested must fail")
	}
}

func TestAC22AnApprovalSaysItsDeadlineTitleAndWhyItExpired(t *testing.T) {
	at := time.Date(2026, 11, 19, 9, 30, 0, 0, time.UTC)
	if got := approved.DeadlineWords(store.Approval{ExpiresAt: at}); got != " (answer by 19 November 2026 09:30 UTC)" {
		t.Fatalf("deadline %q", got)
	}
	if got := approved.DeadlineWords(store.Approval{}); got != "" {
		t.Fatalf("no deadline %q", got)
	}
	step := &plan.Step{ID: "ok", Within: plan.Duration{Value: time.Hour, Text: "1h"}}
	if approved.Text(step, "ok") != "An approval is waiting: ok" || approved.Reason(step) != "no answer within 1h" {
		t.Fatalf("text %q reason %q", approved.Text(step, "ok"), approved.Reason(step))
	}
	step.Title, step.Otherwise = "Refund?", &plan.FailureAction{Reason: tooSlow}
	if approved.Text(step, "ok") != "Refund?" || approved.Reason(step) != tooSlow {
		t.Fatalf("text %q reason %q", approved.Text(step, "ok"), approved.Reason(step))
	}
}

func TestAC22AnExpiredApprovalSaysWhoAnsweredAndWhenItWasDue(t *testing.T) {
	at := time.Date(2026, 11, 19, 9, 30, 0, 0, time.UTC)
	step := &plan.Step{ID: "ok", Within: plan.Duration{Value: time.Hour, Text: "1h"}}
	value := approved.Expired(store.Approval{ID: "apr_1", ExpiresAt: at, Answers: []store.Answer{{By: "sara"}}},
		&events.StepRef{ID: "ok"}, tooSlow)
	if value["approvalId"] != "apr_1" || value["reason"] != tooSlow || !strings.Contains(
		strings.Join([]string{value["answeredBy"].([]any)[0].(string)}, ""), "sara") {
		t.Fatalf("expired %v", value)
	}
	if !approved.Due(at, plan.Duration{}).IsZero() || !approved.Due(at, step.Within).Equal(at.Add(time.Hour)) {
		t.Fatal("a due time is set from now, or zero with no duration")
	}
}
