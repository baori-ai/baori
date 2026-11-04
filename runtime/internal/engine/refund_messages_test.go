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
	fourEyesLabel    = "when order total is over 1000"
	largeRefundID    = "largeRefund"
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

func TestARefundTellsPeopleTheSentenceItsPlanStates(t *testing.T) {
	t.Run("the request is its title and the skipped reason its label", func(t *testing.T) {
		inBubble(t, func(b *bench) {
			runID := runRefundToApproval(b, 140)
			expect(b.t, "messages", outboxTexts(b, largeRefundID)[0], largeRefundTitle)
			b.answer(pendingApproval(b).ID, approveWith(map[string]any{amountKey: 120.0}))
			skipped := named(b.events(runID), events.NameApprovalSkipped)
			if len(skipped) != 1 {
				b.t.Fatalf("got %d skipped approvals, want 1", len(skipped))
			}
			expect(b.t, "reason", skipped[0].Value["reason"], any(fourEyesLabel))
		})
	})
	t.Run("a reopened approval says a value changed, then its title", func(t *testing.T) {
		inBubble(t, func(b *bench) {
			scriptRefund(b, 140)
			b.runToRest(twoPeopleRefund(b.t), refundTicket())
			id := pendingApproval(b).ID
			b.answer(id, store.Answer{By: "chief", Decision: store.ApprovalApproved})
			change := approveWith(map[string]any{amountKey: 120.0})
			change.By = "boss"
			b.answer(id, change)
			texts := outboxTexts(b, largeRefundID)
			expect(b.t, "reopen message", texts[len(texts)-1], "A value changed, approve again: "+largeRefundTitle)
		})
	})
	t.Run("a request after a failed step says so", func(t *testing.T) {
		inBubble(t, func(b *bench) {
			scriptRefund(b, 140)
			b.stub.On("lookups.customer", alwaysFails())
			b.stub.On("fraud", fraudOnTheTicket())
			b.runToRest(refundPlan(b.t), refundTicket())
			b.answer(pendingApproval(b).ID, approveWith(map[string]any{amountKey: 120.0}))
			want := fourEyesTitle + " (a step in this run failed: lookups.customer)"
			expect(b.t, "request message", outboxTexts(b, "fourEyes")[0], want)
		})
	})
}
