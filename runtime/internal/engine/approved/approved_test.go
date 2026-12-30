package approved_test

import (
	"errors"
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

func TestTheApprovalsOfAWriteAreReadInPathOrderAndHeldToTheirAnswers(t *testing.T) {
	binding := func(path string, skipped bool, unordered ...string) *store.Binding {
		return &store.Binding{Path: path, Skipped: skipped, Input: map[string]any{amount: 40}, Unordered: unordered}
	}
	saved := map[string]store.StepResult{
		"b": {Status: events.StatusDone, Binding: binding("pay", false, "note")},
		"a": {Status: events.StatusDone, Binding: binding("pay", false)},
		"c": {Status: events.StatusDone, Binding: binding("pay", true)},
		"d": {Status: events.StatusDone, Binding: binding("other", false)},
		"e": {Status: events.StatusFailed},
	}
	found := approved.Binding(saved, "pay")
	if len(found) != 2 || found[0].Binding.Unordered != nil {
		t.Fatalf("found %+v", found)
	}
	if got := approved.Unordered(found); !strings.Contains(got, "changed note, which has no order") {
		t.Fatalf("got %q", got)
	}
	if approved.Unordered(found[:1]) != "" {
		t.Fatal("no change without order gives no reason")
	}
	result := func(path string) (store.StepResult, bool) { res, ok := saved[path]; return res, ok }
	same := func(map[string]any, any) error { return nil }
	if err := approved.HeldTo([]string{"a", "c"}, result, nil, same); err != nil {
		t.Fatalf("answered and skipped approvals hold: %v", err)
	}
	if err := approved.HeldTo([]string{"e"}, result, nil, same); err == nil {
		t.Fatal("an approval with no answer must refuse")
	}
	refused := func(map[string]any, any) error { return errors.New("changed") }
	if err := approved.HeldTo([]string{"a"}, result, nil, refused); err == nil || !strings.Contains(err.Error(), "at a") {
		t.Fatalf("got %v", err)
	}
}

func TestTheInputsPeopleApprovedAreReadForAWriteAndEachOneItFallsBackFromNearestFirst(t *testing.T) {
	bound := func(path string, value int) store.StepResult {
		return store.StepResult{Binding: &store.Binding{Path: path, Input: map[string]any{amount: value}}}
	}
	saved := map[string]store.StepResult{
		"b": bound("pay.otherwise", 1), "a": bound("pay", 2), "c": bound("other", 3), "d": {},
	}
	found := approved.Inputs(saved, "pay.otherwise")
	if len(found) != 2 || found[0][amount] != 1 || found[1][amount] != 2 {
		t.Fatalf("got %v", found)
	}
	if none := approved.Inputs(saved, ""); len(none) != 0 {
		t.Fatalf("no path gives no input, got %v", none)
	}
}
