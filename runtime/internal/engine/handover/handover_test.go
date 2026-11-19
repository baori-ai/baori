package handover_test

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/handover"
)

func TestTD01M6KW9YJMAc40AHandOverIsWordedAndAddressed(t *testing.T) {
	if got := handover.Text("r1", "refund", "support", "paid"); !strings.Contains(got, "handed to support") {
		t.Errorf("the sentence reads %q", got)
	}
	want := "Run r1 of refund is handed to support: the slow tool step check got no answer by 2026-11-18T16:00:00Z."
	if got := handover.Expired("r1", "refund", "support", "check", "2026-11-18T16:00:00Z"); got != want {
		t.Errorf("the expired sentence reads %q", got)
	}
	if got := handover.Outbox(nil, "support"); got[handover.Channel] != "support" {
		t.Errorf("with no via the message goes to %v", got)
	}
	if got := handover.Outbox(map[string]any{"email": "s@acme.example"}, "support"); got["email"] == nil {
		t.Errorf("the action's via was dropped: %v", got)
	}
	people := handover.People(map[string]map[string]string{"omar": {"slack": "U2"}, "maya": {"slack": "U1"}})
	if len(people) != 2 || people[0]["slack"] != "U1" || people[1]["slack"] != "U2" {
		t.Errorf("the people are %v, want maya then omar", people)
	}
}

func TestAnOutboxLeavesOutTheChannelsThatShowACard(t *testing.T) {
	const card = "slack"
	via := map[string]any{card: "#ops", "email": "ops@example.com"}
	got := handover.OutboxOnly(via, func(key string) bool { return key == card })
	if len(got) != 1 || got["email"] != "ops@example.com" {
		t.Fatalf("got %v", got)
	}
}
