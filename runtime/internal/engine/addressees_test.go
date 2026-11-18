package engine_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/channels"
	"github.com/baori-ai/baori/runtime/internal/channels/slack"
	"github.com/baori-ai/baori/runtime/internal/channels/teams"
	"github.com/baori-ai/baori/runtime/internal/engine"
)

// addressedCard runs a send on a flow whose approval shows nothing and composes its card as every channel does.
func addressedCard(t *testing.T) channels.Card {
	t.Helper()
	var card channels.Card
	inBubble(t, func(b *bench) {
		onMailEngine(b)
		input := mlInput("robin@example.com", "Re: Prices", "Thanks.")
		input["cc"] = []any{"lee@example.com"}
		b.stub.On(wsWriteStep, mapsTo(input))
		mlRun(b)
		approval := pendingApproval(b)
		note := engine.ChannelNote{Kind: engine.NoteRequested, Approval: approval, Agent: "desk", Title: "Approve"}
		card = channels.Compose(note, "http://127.0.0.1:4317")
	})
	return card
}

func holdsInOrder(t *testing.T, channel, text string, want ...string) {
	t.Helper()
	at := -1
	for _, one := range want {
		found := strings.Index(text, one)
		if found <= at {
			t.Fatalf("%s: got %s, want %q after the row before it", channel, text, one)
		}
		at = found
	}
}

func TestAC2ApprovalCardSlackShowsAddresseesWhenShowsOmits(t *testing.T) {
	encoded, _ := json.Marshal(slack.Blocks(addressedCard(t)))
	holdsInOrder(t, "slack", string(encoded), "*From*: "+mlFrom, "*To*: robin@example.com", "*Cc*: lee@example.com")
}

func TestAC3ApprovalCardTeamsShowsAddresseesWhenShowsOmits(t *testing.T) {
	encoded, _ := json.Marshal(teams.Card(addressedCard(t)))
	holdsInOrder(t, "teams", string(encoded), "**From**: "+mlFrom, "**To**: robin@example.com",
		"**Cc**: lee@example.com")
}
