package teams

import (
	"strings"

	"github.com/baori-ai/baori/runtime/internal/channels"
)

// threadMark joins a channel's conversation id and the id of a card's first message into the card's own thread.
const threadMark = ";messageid="

// postOf is the body that starts a card's thread in a channel of the tenant.
func postOf(to, tenant string, card channels.Card) block {
	return block{
		"isGroup":     true,
		"channelData": block{"channel": block{"id": to}, "tenant": block{"id": tenant}},
		"activity":    cardMessage(card),
	}
}

func cardMessage(card channels.Card) block {
	return block{keyType: kindMessage, "summary": "Approval needed: " + card.Title, "attachments": []any{
		attachment(Card(card)),
	}}
}

// updateOf is the body that replaces the card at the first message of its thread.
func updateOf(ref string, card channels.Card) block {
	updated := cardMessage(card)
	_, updated["id"], _ = strings.Cut(ref, threadMark)
	return updated
}

func message(words string) block {
	return block{keyType: kindMessage, keyText: words}
}

// personalOf is the body that sends one person a message of their own, by the id Teams gave the press.
func personalOf(appID, member, tenant string, activity block) block {
	return block{
		"isGroup": false, "bot": block{"id": "28:" + appID}, "members": []any{block{"id": member}},
		"tenantId": tenant, "channelData": block{"tenant": block{"id": tenant}}, "activity": activity,
	}
}

// changeMessage holds the change button alone, for a person to open the change form from.
func changeMessage(card channels.Card) block {
	words := "Change the values of this approval: " + escape(card.Title)
	return block{keyType: kindMessage, "attachments": []any{
		attachment(adaptive([]any{line(words)}, []any{changeButton(card)})),
	}}
}

// threadOf is the reference of a posted card: its thread's conversation id, which names its first message.
func threadOf(got answer) string {
	if strings.Contains(got.ID, threadMark) || got.Activity == "" {
		return got.ID
	}
	return got.ID + threadMark + got.Activity
}
