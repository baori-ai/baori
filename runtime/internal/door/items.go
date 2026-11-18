package door

import (
	"crypto/subtle"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/entries"
)

// DroppedNoItems is why a verified delivery whose nested lists hold no event is answered and starts no run.
const DroppedNoItems = "it carries no event in the lists this connection reads"

// The query fields of a sender's one-time subscribe check, as Meta sends them.
const (
	hubMode      = "hub.mode"
	hubToken     = "hub.verify_token"
	hubChallenge = "hub.challenge"
	hubSubscribe = "subscribe"
)

var plainChallenge = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// itemsOf reads a verified JSON object as the events its sender nests in it: the keys of the path walked, an array at
// any step walked item by item, then each item of each named list of the object reached, carrying that object's kept
// fields. A body that holds none gives an empty list, never a refusal.
func itemsOf(body any, items *entries.Items) []any {
	reached := []any{body}
	for _, key := range items.Path {
		var next []any
		for _, one := range spread(reached) {
			held, _ := one.(map[string]any)
			next = append(next, held[key])
		}
		reached = next
	}
	found := []any{}
	for _, one := range spread(reached) {
		object, _ := one.(map[string]any)
		for _, list := range items.Lists {
			for _, item := range spread([]any{object[list]}) {
				if event, isObject := item.(map[string]any); isObject {
					found = append(found, kept(event, object, items.Keep))
				}
			}
		}
	}
	return found
}

func spread(values []any) []any {
	var flat []any
	for _, value := range values {
		if list, isList := value.([]any); isList {
			flat = append(flat, list...)
			continue
		}
		flat = append(flat, value)
	}
	return flat
}

func kept(event, object map[string]any, keep []string) map[string]any {
	copied := make(map[string]any, len(event)+len(keep))
	for _, field := range keep {
		if value, held := object[field]; held {
			copied[field] = value
		}
	}
	for field, value := range event {
		copied[field] = value
	}
	return copied
}

// idFor is an event's id: its header, or its field joined by a colon with the value of a header named beside it and
// then of the field With names, each when it holds one, so each status of one message has its own id.
func idFor(at entries.DeliveryID, header func(string) string, fields map[string]any) string {
	if at.Field == "" {
		return header(at.Header)
	}
	id := idOf(fields[at.Field])
	if id == "" {
		return ""
	}
	if at.Header != "" {
		id = joined(id, header(at.Header))
	}
	if at.With != "" {
		id = joined(id, idOf(fields[at.With]))
	}
	return id
}

// joined adds a part to an id after a colon when the part holds a value.
func joined(id, part string) string {
	if part == "" {
		return id
	}
	return id + ":" + part
}

// composite says a delivery id is built from a body field and a header, so the id itself names the delivery and a
// repeat compares the id, not the raw body.
func composite(at entries.DeliveryID) bool {
	return at.Field != "" && at.Header != ""
}

// fieldAt is the value of a field of an event, one dot for each nested object.
func fieldAt(fields map[string]any, field string) any {
	var value any = fields
	for name := range strings.SplitSeq(field, ".") {
		held, _ := value.(map[string]any)
		value = held[name]
	}
	return value
}

// Subscribe answers a sender's one-time subscribe check on a webhook path, as Meta sends it before any delivery: the
// challenge when the mode is subscribe and the token matches, in constant time, the value of the env key the route's
// signing names. A route that names no key, an unset key or a wrong token answers nothing.
func Subscribe(route entries.Route, query url.Values, env func(string) string) (string, bool) {
	if route.Signing == nil || route.Signing.VerifyToken == "" {
		return "", false
	}
	want, given := []byte(env(route.Signing.VerifyToken)), []byte(query.Get(hubToken))
	if len(want) == 0 || query.Get(hubMode) != hubSubscribe || subtle.ConstantTimeCompare(want, given) != 1 {
		return "", false
	}
	challenge := query.Get(hubChallenge)
	if !plainChallenge.MatchString(challenge) {
		return "", false
	}
	return challenge, true
}

// SubscribeCheck answers a subscribe check as Subscribe does, after spending one token of the bucket the route's POST
// deliveries spend, before the token is compared, so a weak verify token cannot be guessed faster than the route's
// rate limit. An empty bucket or a store that does not answer turns the check away as it would a delivery.
func (d *Door) SubscribeCheck(route entries.Route, query url.Values, env func(string) string,
	now time.Time,
) (string, Received) {
	if over, refusedNow := d.overLimit(route, now, true); refusedNow {
		return "", over
	}
	challenge, _ := Subscribe(route, query, env)
	return challenge, Received{}
}
