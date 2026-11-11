package door

import (
	"fmt"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/entries"
)

// Repeatable is what a call or delivery names itself with: the key it was sent with, its raw body and when it came.
type Repeatable struct {
	Key  string
	Body []byte
	Now  time.Time
}

// CallRepeat is the repeat key of an http call: the authenticated caller, the route and the Idempotency-Key.
func CallRepeat(verdict Verdict, route entries.Route, call Repeatable) RepeatKey {
	return RepeatKey{
		Scope: callerScope(verdict) + "\x00" + route.Kind + " " + route.Address, Key: call.Key,
		Digest: Digest(call.Body), Window: windowOf(route), Now: call.Now,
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

// callerScope is whose repeat records a call reads: the dev key, a named key, or none on a public route.
func callerScope(verdict Verdict) string {
	switch {
	case verdict.Dev:
		return "dev"
	case verdict.Key.Name != "":
		return "key:" + verdict.Key.Name
	default:
		return "none"
	}
}

func windowOf(route entries.Route) time.Duration {
	return time.Duration(route.RepeatWindow) * time.Second
}
