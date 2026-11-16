package door

import (
	"encoding/json"
	"net/http"
)

// hinted answers an unsigned notice on a hint route. Its sender signs nothing, so nothing in it is trusted: the run
// gets only the id its delivery id field carries, as the one field of its input, and fetches the item itself with
// the route's fetch tool. A notice with no id, or a null one, is refused, and a repeat counts once by that id.
func hinted(delivery Delivery) Received {
	var body any
	if err := json.Unmarshal(delivery.Body, &body); err != nil {
		return turnedAway(http.StatusUnprocessableEntity, NotJSON, "body not JSON")
	}
	fields, _ := body.(map[string]any)
	field := delivery.Route.Signing.DeliveryID.Field
	id := idOf(fields[field])
	if id == "" {
		return turnedAway(http.StatusBadRequest, NoDeliveryID, "no delivery id")
	}
	input := map[string]any{field: id}
	held, _ := json.Marshal(input)
	return Received{DeliveryID: id, Input: input, hint: held}
}

// RepeatBody is what a delivery's repeat is compared by: the raw body, or for a hint notice the id it names, so a
// second notice for the same item counts once however else its body differs.
func (r Received) RepeatBody(raw []byte) []byte {
	if r.hint != nil {
		return r.hint
	}
	return raw
}
