package mailtext

import (
	"strings"
	"testing"
	"time"
)

func approvalSample(details bool) Approval {
	return Approval{
		Agent: "refund", Environment: "production", Runtime: "https://ops.example.com",
		Link: "https://ops.example.com/approve/TOKEN", Expires: time.Date(2026, 11, 22, 9, 30, 0, 0, time.UTC),
		Details: details, Title: "Refund order 1042 to Nadia",
		Shows: map[string]any{"amount": 140, "customer": "Nadia Verhoeven"},
	}
}

// @obligation AC-91
func TestNoBusinessDetailsByDefault(t *testing.T) {
	subject, body := ApprovalText(approvalSample(false))
	if subject != "An approval is waiting in refund, production" {
		t.Fatalf("the subject is %q", subject)
	}
	for _, detail := range []string{"Refund order", "Nadia", "140", "amount", "customer"} {
		if strings.Contains(subject+body, detail) {
			t.Errorf("the default email carries the business detail %q:\n%s", detail, body)
		}
	}
	for _, want := range []string{
		"https://ops.example.com/approve/TOKEN\n", "expires on 22 November 2026 at 09:30 UTC.",
		"sent by your runtime at https://ops.example.com.", "Opening the link answers nothing.",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the email lacks %q:\n%s", want, body)
		}
	}
	_, detailed := ApprovalText(approvalSample(true))
	for _, want := range []string{"It asks: Refund order 1042 to Nadia\n", "amount: 140\ncustomer: Nadia Verhoeven\n"} {
		if !strings.Contains(detailed, want) {
			t.Errorf("the email with details lacks %q:\n%s", want, detailed)
		}
	}
}

// @obligation AC-90
func TestAnApprovalEmailCarriesNoAnswerButton(t *testing.T) {
	plain := approvalSample(false)
	plain.Environment = ""
	subject, body := ApprovalText(plain)
	if subject != "An approval is waiting in refund" || strings.Contains(body, "decision=") ||
		strings.Contains(strings.ToLower(body), "approve this") || strings.Count(body, "https://ops.example.com/") != 1 {
		t.Fatalf("the email offers an answer of its own:\n%s", body)
	}
}
