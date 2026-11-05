package engine_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const (
	largeRefundTitle = "When order total is over 100, support lead approves within 2 days"
	fourEyesTitle    = "When order total is over 1000, support lead and finance approve within 2 days"
	deadlineNote     = " (answer by 3 January 2000 00:00 UTC)"
	fourEyesLabel    = "when order total is over 1000"
	largeRefundID    = "largeRefund"
	approveAgain     = "A value changed, approve again: "
	failedNote       = " (a step in this run failed: lookups.customer)"
)

func outboxTexts(b *bench, path string) []string {
	b.t.Helper()
	messages, err := b.store.Outbox()
	if err != nil {
		b.t.Fatalf("reading the outbox: %v", err)
	}
	texts := make([]string, 0, len(messages))
	for _, message := range messages {
		if message.Path == path {
			texts = append(texts, message.Text)
		}
	}
	return texts
}

// twoPeopleRefund is the refund plan with two approvers on the large refund, since one approver has nothing to reopen.
func twoPeopleRefund(t *testing.T) *plan.Plan {
	t.Helper()
	refund := refundPlan(t)
	for i := range refund.Steps {
		if refund.Steps[i].ID == largeRefundID {
			refund.Steps[i].Approvers = []string{"chief", "boss"}
			refund.Steps[i].Count = 2
		}
	}
	return refund
}

func requestedText(b *bench) string {
	b.t.Helper()
	runRefundToApproval(b, 140)
	return outboxTexts(b, largeRefundID)[0]
}

func skippedReason(b *bench) string {
	b.t.Helper()
	runID := runRefundToApproval(b, 140)
	b.answer(pendingApproval(b).ID, approveWith(map[string]any{amountKey: 120.0}))
	skipped := named(b.events(runID), events.NameApprovalSkipped)
	if len(skipped) != 1 {
		b.t.Fatalf("got %d skipped approvals, want 1", len(skipped))
	}
	reason, _ := skipped[0].Value["reason"].(string)
	return reason
}

func reopenedText(b *bench) string {
	b.t.Helper()
	scriptRefund(b, 140)
	b.runToRest(twoPeopleRefund(b.t), refundTicket())
	id := pendingApproval(b).ID
	b.answer(id, store.Answer{By: "chief", Decision: store.ApprovalApproved})
	change := approveWith(map[string]any{amountKey: 120.0})
	change.By = "boss"
	b.answer(id, change)
	texts := outboxTexts(b, largeRefundID)
	return texts[len(texts)-1]
}

func afterFailureText(b *bench) string {
	b.t.Helper()
	scriptRefund(b, 140)
	b.stub.On("lookups.customer", alwaysFails())
	b.stub.On("fraud", fraudOnTheTicket())
	b.runToRest(refundPlan(b.t), refundTicket())
	b.answer(pendingApproval(b).ID, approveWith(map[string]any{amountKey: 120.0}))
	return outboxTexts(b, "fourEyes")[0]
}

func TestARefundTellsPeopleTheSentenceItsPlanStates(t *testing.T) {
	cases := []struct {
		name string
		play func(b *bench) string
		want string
	}{
		{"the request is its title and its deadline", requestedText, largeRefundTitle + deadlineNote},
		{"the skipped reason is its label", skippedReason, fourEyesLabel},
		{"a reopened approval says a value changed, then its title", reopenedText, approveAgain + largeRefundTitle},
		{"a request after a failed step says so", afterFailureText, fourEyesTitle + deadlineNote + failedNote},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				expect(b.t, "text", tc.play(b), tc.want)
			})
		})
	}
}
