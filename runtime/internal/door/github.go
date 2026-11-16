package door

import (
	"net/http"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/entries"
)

// GitHubEventHeader is where GitHub names the event a delivery carries.
const GitHubEventHeader = "X-GitHub-Event"

// The reasons a verified GitHub delivery is answered and starts nothing.
const (
	DroppedPing     = "ping"
	DroppedUnlisted = "not listed"
)

// gitHub reads a verified delivery on a github route: a ping is answered and starts nothing, a delivery with no id is
// refused, one whose event names no listed value is answered and dropped, and any other starts a run with the event
// name from X-GitHub-Event and the payload.
func gitHub(delivery Delivery, fields map[string]any, input any) Received {
	event := delivery.Header.Get(GitHubEventHeader)
	if event == DroppedPing {
		return Received{Dropped: DroppedPing}
	}
	signed := delivery.Route.Signing
	id := delivery.Header.Get(signed.DeliveryID.Header)
	if id == "" {
		return turnedAway(http.StatusBadRequest, NoDeliveryID, "no delivery id")
	}
	if !listed(signed.Listed, fields) {
		return Received{Dropped: DroppedUnlisted}
	}
	return Received{DeliveryID: id, Input: map[string]any{inputEvent: event, inputPayload: input}}
}

// listed says whether an event names one of the listed values in its field, compared without case as GitHub names
// are. A route that lists nothing lets every event through.
func listed(list *entries.Listed, fields map[string]any) bool {
	if list == nil {
		return true
	}
	var value any = fields
	for name := range strings.SplitSeq(list.Field, ".") {
		held, _ := value.(map[string]any)
		value = held[name]
	}
	named, _ := value.(string)
	for _, one := range list.Values {
		if named != "" && strings.EqualFold(named, one) {
			return true
		}
	}
	return false
}

// Answer is the body of a delivery answered with no run: why it was dropped, or Slack's challenge.
func (r Received) Answer() map[string]string {
	if r.Dropped != "" {
		return map[string]string{"dropped": r.Dropped}
	}
	return map[string]string{"challenge": r.Challenge}
}
