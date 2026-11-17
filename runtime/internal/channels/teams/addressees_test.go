package teams

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/channels"
	"github.com/baori-ai/baori/runtime/internal/channels/channeltest"
)

func TestAC8TeamsShowsFromToAndCcInOrderAboveTheOtherValues(t *testing.T) {
	text := shown(Card(channeltest.AddressedCard(2)))
	from := strings.Index(text, "**From**: desk@example.com")
	to := strings.Index(text, "**To**: person0@example.com, person1@example.com")
	cc := strings.Index(text, "**Cc**: nobody named")
	amount := strings.Index(text, "**Amount**: 140")
	if from < 0 || to < from || cc < to || amount < cc {
		t.Errorf("got %s, want From, To and Cc in order above the amount", text)
	}
	if strings.Contains(text, channels.InConsole) || strings.Contains(text, `"isVisible"`) {
		t.Errorf("got %s, want every row shown and no console line for two people", text)
	}
}

func TestAC7ATeamsCardPastItsLimitShowsTheCountAndSendsTheApproverToTheConsole(t *testing.T) {
	card := channeltest.AddressedCard(200)
	text := shown(Card(card))
	for _, want := range []string{
		"**From**: desk@example.com", "**To**: 200 addresses", "**Cc**: nobody named",
		channels.InConsole, "[Open the run page](" + card.RunLink + ").",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("got %s, want it to hold %q", text, want)
		}
	}
	if strings.Contains(text, "person199@example.com") {
		t.Error("the card lists a name past its limit")
	}
}
