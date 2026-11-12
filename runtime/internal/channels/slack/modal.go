package slack

import (
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/channels"
)

// changeCallback names the change modal, so a submission of any other view is no press of a card.
const changeCallback = "baori_change"

// Modal is the views.open body of the change form: exactly the fields a person may change, each prefilled with its
// proposed value and a plain label. The approval and revision ride in private_metadata, nothing else.
func Modal(trigger string, card channels.Card) block {
	inputs := make([]any, 0, len(card.Values))
	for _, value := range card.Values {
		inputs = append(inputs, block{
			"type": "input", "block_id": value.Name, "label": text("plain_text", label(value.Name)),
			"element": block{
				"type": "plain_text_input", "action_id": "value", "initial_value": fmt.Sprint(value.Approved),
			},
		})
	}
	return block{"trigger_id": trigger, "view": block{
		"type": "modal", "callback_id": changeCallback, "private_metadata": valueOf(card), "notify_on_close": true,
		"title": text("plain_text", "Change and approve"), "submit": text("plain_text", "Approve"),
		"close": text("plain_text", "Cancel"), "blocks": inputs,
	}}
}

// FieldErrors is the answer to a submission that cannot be taken: a sentence beside each field at fault.
func FieldErrors(problems map[string]string) []byte {
	return encoded(block{"response_action": "errors", "errors": problems})
}
