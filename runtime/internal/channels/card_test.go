package channels_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/channels"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/store"
)

func refundNote() engine.ChannelNote {
	return engine.ChannelNote{
		Kind: engine.NoteRequested, Agent: "refund", Title: "Approve the refund", Risk: "medium",
		Via: map[string]any{slackChannel: "#refund-approvals", "email": true},
		Approval: store.Approval{
			ID: firstApproval, RunID: "run_1", Approvers: []string{supportLead}, Count: 1, CanChange: []string{
				amountField,
				noteField,
			},
			Status: store.ApprovalPending, Revision: 1, ExpiresAt: time.Unix(1793800800, 0),
			Shows: map[string]any{
				"order.id": "1042", "customer.name": "Ada Lovelace",
				"customer.email": "ada@example.com", noteField: "x",
			},
			Proposed: map[string]any{amountField: 140, "orderId": "1042"},
		},
	}
}

func TestAC38TheCardShowsOnlyWhatAPersonMayChange(t *testing.T) {
	card := channels.Compose(refundNote(), "http://127.0.0.1:4317/")
	want := []channels.Value{{Name: amountField, Proposed: 140, Approved: 140}, {
		Name: noteField, Proposed: "x",
		Approved: "x",
	}}
	if !reflect.DeepEqual(card.Values, want) || card.RunLink != "http://127.0.0.1:4317/?run=run_1" {
		t.Errorf("got %+v %s, want the amount and note only, and the run page link", card.Values, card.RunLink)
	}
	if !reflect.DeepEqual(card.Buttons(), []string{"approve", "refuse", "change"}) || card.HighRisk() {
		t.Errorf("got %v, want approve, refuse and change", card.Buttons())
	}
}

func TestACardMovesThroughItsStates(t *testing.T) {
	note := refundNote()
	note.Approval.CanChange = nil
	open := channels.Compose(note, "")
	if !reflect.DeepEqual(open.Buttons(), []string{"approve", "refuse"}) {
		t.Errorf("got %v, want no change button with nothing to change", open.Buttons())
	}
	cases := []struct {
		status, state, decision string
	}{
		{store.ApprovalApproved, store.CardAnswered, store.ApprovalApproved},
		{store.ApprovalDeclined, store.CardAnswered, store.ApprovalDeclined},
		{store.ApprovalExpired, store.CardExpired, ""},
	}
	for _, c := range cases {
		note.Approval.Status = c.status
		card := channels.Compose(note, "")
		if card.State != c.state || card.Decision != c.decision || card.Buttons() != nil {
			t.Errorf("%s: got %s %s %v", c.status, card.State, card.Decision, card.Buttons())
		}
	}
	note.Approval.Status, note.Risk = store.ApprovalPending, "high"
	if card := channels.Compose(note, ""); card.Buttons() != nil || !card.HighRisk() {
		t.Error("AC-21: got buttons on a high-risk card")
	}
	voided := open.Voided("C1:2")
	if voided.State != store.CardVoided || voided.ReplacedBy != "C1:2" {
		t.Errorf("got %+v, want it replaced", voided)
	}
}

func TestAC3AChangedValueShowsBothAndAnEqualOneDoesNot(t *testing.T) {
	note := refundNote()
	note.Approval.Agreed = map[string]any{amountField: 120.0, noteField: "x"}
	note.Approval.Answers = []store.Answer{{By: saraName, Decision: store.ApprovalApproved}}
	card := channels.Compose(note, "")
	if !card.Values[0].Changed || card.Values[0].Approved != 120.0 || card.Values[1].Changed {
		t.Errorf("got %+v, want only the amount changed", card.Values)
	}
	if card.Answers[0].Via != "console" {
		t.Errorf("got %q, want an answer with no channel read as the console", card.Answers[0].Via)
	}
	note.Approval.Agreed = map[string]any{amountField: 140.0}
	if channels.Compose(note, "").Values[0].Changed {
		t.Error("got 140.0 over 140 read as a change")
	}
}

func TestAC20AFailureIsNamedByItsReasonOnly(t *testing.T) {
	err := &channels.SendError{Reason: rateLimited}
	if err.Error() != "the channel refused the call: ratelimited" {
		t.Errorf("got %q", err.Error())
	}
	if !errors.Is(context.DeadlineExceeded, context.DeadlineExceeded) {
		t.Fatal("unreachable")
	}
}

const deskFrom = "desk@example.com"

func asWritten(row channels.Addressee) string {
	return row.Label + ": " + row.Text
}

func TestAC7TheSharedCardCarriesTheAddresseeRowsAndCountsThemPastALimit(t *testing.T) {
	note := refundNote()
	note.Approval.Shows["baori.addressees"] = []any{
		map[string]any{"label": "From", "names": []any{deskFrom}, "text": deskFrom},
		map[string]any{
			"label": "To", "names": []any{"a@example.com", "b@example.com"}, "text": "a@example.com, b@example.com",
		},
	}
	card := channels.Compose(note, "http://127.0.0.1:4317/")
	rows, counted := card.AddresseeRows(1000, asWritten)
	if counted || len(rows) != 2 || rows[1].Text != "a@example.com, b@example.com" ||
		rows[0].Names[0] != deskFrom {
		t.Fatalf("the rows are %+v, counted %t", rows, counted)
	}
	rows, counted = card.AddresseeRows(10, asWritten)
	if !counted || rows[0].Text != deskFrom || rows[1].Text != "2 addresses" {
		t.Errorf("past the limit the rows are %+v, counted %t", rows, counted)
	}
	if got := channels.Compose(refundNote(), "").Addressees; len(got) != 0 {
		t.Errorf("an approval with no rows gave %+v", got)
	}
}
