// Package channeltest holds the conformance assertions every approval channel driver runs: the Slack fake and the
// Slack live client now, the Teams driver next, unchanged. It is test code in a package the tests of every driver can
// import, the way schematest is.
package channeltest

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/channels"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// The approval, field and message reference the assertions use more than once.
const (
	firstApproval = "apr_1"
	amountField   = "amount"
	cardRef       = "C1:1.2"
)

// Harness is a driver under test and how its channel would send a press of one of its cards.
type Harness struct {
	Driver channels.Driver
	Body   func(press channels.Press) []byte
}

// Card is the open card the assertions post: a medium-risk refund with an amount a person may change.
func Card() channels.Card {
	return channels.Card{
		ApprovalID: firstApproval, Revision: 1, Agent: "refund", RunID: "run_1", Title: "Approve the refund",
		Values: []channels.Value{{Name: amountField, Proposed: 140.0, Approved: 140.0}}, Risk: "medium",
		Approvers: []string{"support-lead"}, Count: 1, Deadline: time.Unix(1793800800, 0), State: store.CardOpen,
		RunLink: "http://127.0.0.1:4317/?run=run_1",
	}
}

// AddressedCard is Card for a send to the given number of people, its From fixed and its Cc empty.
func AddressedCard(people int) channels.Card {
	card := Card()
	to := make([]string, 0, people)
	for at := range people {
		to = append(to, fmt.Sprintf("person%d@example.com", at))
	}
	card.Addressees = []channels.Addressee{
		{Label: "From", Names: []string{"desk@example.com"}, Text: "desk@example.com"},
		{Label: "To", Names: to, Text: strings.Join(to, ", ")},
		{Label: "Cc", Names: []string{}, Text: "nobody named"},
	}
	return card
}

// Run checks a driver: every call a card needs answers, and every press its channel sends reads back as itself.
func Run(t *testing.T, h Harness) {
	t.Helper()
	for _, problem := range Problems(h) {
		t.Error(problem)
	}
}

// Problems lists what a driver gets wrong, nothing when it conforms.
func Problems(h Harness) []string {
	problems := sends(h.Driver)
	for _, press := range presses() {
		got, err := h.Driver.Pressed(h.Body(press))
		if want := expected(press); err != nil || !reflect.DeepEqual(got, want) {
			problems = append(problems, fmt.Sprintf("a %s press: got %+v %v, want %+v", press.Kind, got, err, want))
		}
	}
	other := []byte("payload=%7B%22type%22%3A%22shortcut%22%7D")
	if _, err := h.Driver.Pressed(other); !errors.Is(err, channels.ErrNotAPress) {
		problems = append(problems, fmt.Sprintf("another payload: got %v, want ErrNotAPress", err))
	}
	if len(h.Driver.FieldErrors(map[string]string{amountField: "Give a number."})) == 0 {
		problems = append(problems, "field errors: got no answer, want a sentence per field")
	}
	return problems
}

func presses() []channels.Press {
	user := "U01SUPPORT1"
	return []channels.Press{
		{Kind: channels.PressApprove, User: user, Approval: firstApproval, Revision: 1, Trigger: "t1", Ref: cardRef},
		{Kind: channels.PressRefuse, User: user, Approval: firstApproval, Revision: 1, Trigger: "t1", Ref: cardRef},
		{Kind: channels.PressChange, User: user, Approval: firstApproval, Revision: 2, Trigger: "t2", Ref: cardRef},
		{
			Kind: channels.PressSubmit, User: user, Approval: firstApproval, Revision: 2,
			Change: map[string]string{amountField: "120"},
		},
		{Kind: channels.PressClosed, User: user, Approval: firstApproval, Revision: 2},
	}
}

func expected(press channels.Press) channels.Press {
	want := press
	if press.Kind == channels.PressSubmit || press.Kind == channels.PressClosed {
		want.Trigger, want.Ref = "", ""
	}
	if press.Kind == channels.PressClosed {
		want.Change = nil
	}
	return want
}

func sends(driver channels.Driver) []string {
	ctx := context.Background()
	ref, err := driver.Post(ctx, "#refund-approvals", Card())
	if err != nil || ref == "" {
		return []string{fmt.Sprintf("post: got %q %v, want a reference", ref, err)}
	}
	answered := Card()
	answered.State, answered.Decision = store.CardAnswered, store.ApprovalApproved
	answered.Answers = []channels.Answered{{By: "sara", Decision: store.ApprovalApproved, Via: "slack"}}
	calls := []struct {
		name string
		call func() error
	}{
		{"update", func() error { return driver.Update(ctx, ref, answered) }},
		{"reply", func() error { return driver.Reply(ctx, ref, "Reminder: this approval is still waiting.") }},
		{"ephemeral", func() error { return driver.Ephemeral(ctx, ref, "U09NOBODY1", "You are not set up here.") }},
		{"modal", func() error { return driver.OpenChange(ctx, "t1", Card()) }},
	}
	problems := []string{}
	for _, c := range calls {
		if err := c.call(); err != nil {
			problems = append(problems, fmt.Sprintf("%s: got %v, want it sent", c.name, err))
		}
	}
	return problems
}
