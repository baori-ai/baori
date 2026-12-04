package door

import (
	"fmt"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/entries"
)

// Repeatable is what a call or delivery names itself with: the key it was sent with, its raw body, the delivery
// address it picked with Baori-Deliver-To (empty when it picked none) and when it came.
type Repeatable struct {
	Key     string
	Body    []byte
	Deliver string
	Now     time.Time
}

// CallRepeat is the repeat key of an http call: the authenticated caller, the route and the Idempotency-Key. The
// request it stands for is its body and the delivery address it picked, so the same key with the same body and
// another address is another request, refused as OtherRequest, never a replay that keeps the first address. A body
// is JSON, which holds no raw NUL, so body and address cannot run together.
func CallRepeat(verdict Verdict, route entries.Route, call Repeatable) RepeatKey {
	digest := Digest(call.Body)
	if call.Deliver != "" {
		digest = Digest([]byte(string(call.Body) + "\x00" + call.Deliver))
	}
	return RepeatKey{
		Scope: callerScope(verdict) + "\x00" + route.Kind + " " + route.Address, Key: call.Key,
		Digest: digest, Window: windowOf(route), Now: call.Now,
	}
}

// DeliveryRepeat is the repeat key of a webhook delivery: the source, the connection and the delivery id.
func DeliveryRepeat(route entries.Route, call Repeatable) RepeatKey {
	connection := ""
	if route.Signing != nil {
		connection = route.Signing.Connection
	}
	return RepeatKey{
		Scope: "webhook:" + route.Source + "\x00" + connection, Key: call.Key,
		Digest: Digest(call.Body), Window: windowOf(route), Now: call.Now,
	}
}

// EventRepeat is the repeat key of one event of a delivery to one route: the source, the connection and the agent,
// and the event's own id. A vendor's event id names one event, so the digest is of its type and id: a resent event
// whose delivery count or other bookkeeping changed is still the same event.
func EventRepeat(route entries.Route, event Event, now time.Time) RepeatKey {
	return RepeatKey{
		Scope: "webhook:" + route.Source + "\x00" + route.Signing.Connection + "\x00" + route.Agent, Key: event.ID,
		Digest: Digest([]byte(event.Type + "\x00" + event.ID)), Window: windowOf(route), Now: now,
	}
}

// OtherBody is the 422 sentence for a repeat key sent again with another body: a delivery id on a webhook path, an
// Idempotency-Key on any other.
func OtherBody(path string) string {
	if IsWebhookPath(path) {
		return OtherDelivery
	}
	return OtherRequest
}

// InputRefused is the 422 sentence for a webhook body the agent's input schema refuses, naming the field path only.
func InputRefused(problem string) string {
	return fmt.Sprintf(
		"This delivery does not match the input of the agent: %s. Send a body its input schema accepts.", problem)
}

// IsWebhookPath says whether a request path is under /webhooks/.
func IsWebhookPath(path string) bool {
	return strings.HasPrefix(path, "/webhooks/")
}

// callerScope is whose repeat records and rate limit a call reads: the dev key, a named key, a signed-in person, or
// none on a public route.
func callerScope(verdict Verdict) string {
	switch {
	case verdict.Dev:
		return "dev"
	case verdict.Person != nil:
		return verdict.Person.Kind + ":" + verdict.Person.Name()
	case verdict.Key.Name != "":
		return "key:" + verdict.Key.Name
	default:
		return "none"
	}
}

func windowOf(route entries.Route) time.Duration {
	return time.Duration(route.RepeatWindow) * time.Second
}
