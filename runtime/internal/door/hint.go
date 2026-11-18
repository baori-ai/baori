package door

import (
	"encoding/json"
	"mime"
	"net/http"
	"net/url"

	"github.com/baori-ai/baori/runtime/internal/signing"
)

// NotForm is the sentence for a hint notice sent as a form whose body cannot be read as one.
const NotForm = "This delivery's form body cannot be read, so it cannot start a run. Send the notice as a form."

const formType = "application/x-www-form-urlencoded"

// hinted answers an unsigned notice on a hint route. Its sender signs nothing, so nothing in it is trusted: the run
// gets only the id its delivery id field carries, as the one field of its input, and fetches the item itself with
// the route's fetch tool. A notice with no id, or a null one, is refused, and a repeat counts once by that id. A
// notice sent as a form, as Mollie's are, is read as its fields, and a field named more than once carries no id.
func hinted(delivery Delivery) Received {
	fields, refusal, read := hintFields(delivery)
	if !read {
		return refusal
	}
	field := delivery.Route.Signing.DeliveryID.Field
	id := idOf(fields[field])
	if id == "" {
		return turnedAway(http.StatusBadRequest, NoDeliveryID, "no delivery id")
	}
	input := map[string]any{field: id}
	held, _ := json.Marshal(input)
	return Received{DeliveryID: id, Input: input, keyed: held}
}

// hintFields reads a notice's fields from its form body when its Content-Type names a form, else from its JSON body.
func hintFields(delivery Delivery) (map[string]any, Received, bool) {
	if isForm(delivery.Header) {
		return formFields(delivery.Body)
	}
	var body any
	if err := json.Unmarshal(delivery.Body, &body); err != nil {
		return nil, turnedAway(http.StatusUnprocessableEntity, NotJSON, "body not JSON"), false
	}
	fields, _ := body.(map[string]any)
	return fields, Received{}, true
}

// bodyOf reads a verified delivery's body: a twilio delivery sent as a form, as Twilio sends its messaging webhooks,
// as its form fields, and any other as JSON, its nested events listed when its signing names where they sit.
func bodyOf(delivery Delivery) (any, Received) {
	if delivery.Route.Signing.Scheme == signing.SchemeTwilio && isForm(delivery.Header) {
		fields, refusal, _ := formFields(delivery.Body)
		return fields, refusal
	}
	var input any
	if err := json.Unmarshal(delivery.Body, &input); err != nil {
		return nil, turnedAway(http.StatusUnprocessableEntity, NotJSON, "body not JSON")
	}
	if items := delivery.Route.Signing.Items; items != nil {
		return itemsOf(input, items), Received{}
	}
	return input, Received{}
}

func isForm(header http.Header) bool {
	kind, _, err := mime.ParseMediaType(header.Get("Content-Type"))
	return err == nil && kind == formType
}

// formFields reads a form body as its fields. A field named more than once is left out, so it carries no id.
func formFields(body []byte) (map[string]any, Received, bool) {
	values, err := url.ParseQuery(string(body))
	if err != nil {
		return nil, turnedAway(http.StatusUnprocessableEntity, NotForm, "body not a form"), false
	}
	fields := map[string]any{}
	for key, list := range values {
		if len(list) == 1 {
			fields[key] = list[0]
		}
	}
	return fields, Received{}, true
}

// RepeatBody is what a delivery's repeat is compared by: the raw body, or for a hint notice or a delivery whose id is
// built from its body and a header the id it names, so a second notice for the same item counts once however else
// its body differs.
func (r Received) RepeatBody(raw []byte) []byte {
	if r.keyed != nil {
		return r.keyed
	}
	return raw
}
