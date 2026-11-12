package slack

import (
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/channels"
)

// changeCallback names the change modal, so a submission of any other view is no press of a card.
const changeCallback = "baori_change"

// Modal is the views.open body of the change form: exactly the fields a person may change, each prefilled with its
// proposed value and a plain label. The approval and revision ride in private_metadata, nothing else.
func Modal(trigger string, card channels.Card) map[string]any {
	inputs := make([]any, 0, len(card.Values))
	for _, value := range card.Values {
		inputs = append(inputs, block{
			keyType: "input", "block_id": value.Name, "label": text("plain_text", label(value.Name)),
			"element": block{
				keyType: "plain_text_input", keyAction: keyValue, "initial_value": fmt.Sprint(value.Approved),
			},
		})
	}
	return block{"trigger_id": trigger, "view": block{
		keyType: "modal", "callback_id": changeCallback, "private_metadata": valueOf(card), "notify_on_close": true,
		"title": text("plain_text", "Change and approve"), "submit": text("plain_text", "Approve"),
		"close": text("plain_text", "Cancel"), keyBlocks: inputs,
	}}
}

// FieldErrors is the answer to a submission that cannot be taken: a sentence beside each field at fault.
func FieldErrors(problems map[string]string) []byte {
	return encoded(block{"response_action": "errors", "errors": problems})
}
