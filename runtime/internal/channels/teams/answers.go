package teams

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/channels"
)

// messageType is the invoke answer of an Action.Execute that shows a message to the person who pressed only.
const messageType = "application/vnd.microsoft.activity.message"

// Form is the answer to a task/fetch invoke that opens the change form as a dialog: exactly the fields a person may
// change, each prefilled with its value and a plain label. The approval and revision ride in the submit's data,
// nothing else. Closing the dialog sends Teams nothing, so no answer is recorded.
func Form(card channels.Card) []byte {
	return encoded(block{keyTask: block{keyType: "continue", keyValue: block{
		keyTitle: "Change and approve", "card": attachment(formCard(card)),
	}}})
}

func formCard(card channels.Card) block {
	inputs := make([]any, 0, len(card.Values))
	for _, value := range card.Values {
		inputs = append(inputs, block{
			keyType: "Input.Text", "id": value.Name, "label": label(value.Name), keyValue: fmt.Sprint(value.Approved),
			"isRequired": true,
		})
	}
	submit := block{keyType: submitKind, keyTitle: "Approve", keyData: block{keyMeta: metaOf(card)}}
	return adaptive(inputs, []any{submit})
}

// Said is the answer to a press that only its presser sees: a message in the dialog for a change form, and a message
// beside the card for a button.
func Said(press channels.Press, text string) []byte {
	if press.Kind == channels.PressSubmit || press.Kind == channels.PressChange {
		return encoded(block{keyTask: block{keyType: kindMessage, keyValue: text}})
	}
	return encoded(block{"statusCode": 200, keyType: messageType, keyValue: text})
}

// FieldErrors is the answer to a change that cannot be taken: a sentence for each field at fault, in the dialog.
func FieldErrors(problems map[string]string) []byte {
	lines := make([]string, 0, len(problems))
	for _, name := range slices.Sorted(maps.Keys(problems)) {
		lines = append(lines, label(name)+": "+problems[name])
	}
	return encoded(block{keyTask: block{keyType: kindMessage, keyValue: strings.Join(lines, " ")}})
}

// encoded writes a body as Teams reads it, with no HTML escaping of the markup a card uses.
func encoded(value any) []byte {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return []byte("{}")
	}
	return bytes.TrimSuffix(buffer.Bytes(), []byte("\n"))
}
