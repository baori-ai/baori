package door

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/signing"
)

// The sentences of a webhook delivery refused after its signature verified.
const (
	NoDeliveryID = "This delivery carries no delivery id, so a retry of it could start a second run. " +
		"Send it with the delivery id its sender sets."
	NotJSON      = "This delivery's body is not JSON, so it cannot start a run. Send the event as JSON."
	TooManyCalls = "Too many deliveries from this sender. Try again in %d seconds."
	OtherAccount = "This delivery comes from another account than its connection's, so it cannot start a run. " +
		"Check the account set on the connection in config/connections.ts."
	NoEvents = "This delivery carries no event, or an event with no id, so it cannot start a run. " +
		"Send each event with the id its sender sets."
)

// Delivery is what the webhook door is shown: the route, the raw body read once, its headers, the time, how to
// read a signing secret from the guard's environment by its key name, the request, whose method and address a
// scheme may sign, and the published keys the teams scheme checks a token against.
type Delivery struct {
	Route   entries.Route
	Header  http.Header
	Body    []byte
	Now     time.Time
	Env     func(string) string
	Request *http.Request
	Keys    signing.TeamsKeys
}

// Received is the door's answer to a delivery. A status of 0 lets it start a run, answer Slack's challenge, or answer
// a delivery it drops, saying why.
type Received struct {
	Verdict
	Reason     string
	Challenge  string
	Dropped    string
	DeliveryID string
	Input      any
	keyed      []byte
}

// Unset is the sentence for a connection whose signing secret is not set: it names the env key, never a value.
func Unset(key string) string {
	return fmt.Sprintf("This webhook cannot be verified, as its signing secret %s is not set on the guard. "+
		"Set %s in .env or the environment, then restart the guard.", key, key)
}

// The fixed reasons a refused delivery is logged under. A reason is never a value the delivery carried.
const (
	reasonStoreDown    = "the store did not answer"
	reasonOverLimit    = "over the rate limit"
	reasonSecretUnset  = "signing secret not set"
	reasonUnverified   = "signature not verified"
	reasonOtherAccount = "another account"
	reasonNoDeliveryID = "no delivery id"
	reasonOverCap      = "over the event cap"
	reasonEventNoID    = "an event with no id"
	reasonNoEvent      = "no event"
	reasonNotFetched   = "the item could not be fetched"
	reasonNotJSON      = "body not JSON"
	reasonNotForm      = "body not a form"
)

// reasonRefused is the reason logged for a refusal with none of the fixed reasons.
const reasonRefused = "refused"

func reasons() []string {
	return []string{
		reasonStoreDown, reasonOverLimit, reasonSecretUnset, reasonUnverified, reasonOtherAccount, reasonNoDeliveryID,
		reasonOverCap, reasonEventNoID, reasonNoEvent, reasonNotFetched, reasonNotJSON, reasonNotForm,
	}
}

// LoggedReason is the reason a refused delivery is logged under: the fixed reason it was refused for, taken from the
// door's own list, never a value of the request, so no header, signature or key can reach a log line through it.
func (r Received) LoggedReason() string {
	for _, known := range reasons() {
		if r.Reason == known {
			return known
		}
	}
	return reasonRefused
}

func turnedAway(status int, sentence, reason string) Received {
	return Received{Verdict: refused(status, sentence), Reason: reason}
}

func (d *Door) overLimit(route entries.Route, now time.Time, spend bool) (Received, bool) {
	return d.overLimitOf("webhook:"+route.Source, route, now, spend)
}

func (d *Door) overLimitOf(key string, route entries.Route, now time.Time, spend bool) (Received, bool) {
	ok, wait, err := d.Limiter.take(key, route, now, spend)
	if err != nil {
		return turnedAway(http.StatusServiceUnavailable, StoreDown, reasonStoreDown), true
	}
	if ok {
		return Received{}, false
	}
	over := turnedAway(http.StatusTooManyRequests, "", reasonOverLimit)
	over.RetryAfter = wait
	over.Sentence = fmt.Sprintf(TooManyCalls, over.RetrySeconds())
	return over, true
}

// Receive checks a webhook delivery in order: Verify, then Slack's challenge and the delivery id. Nothing is parsed
// before the signature verifies, and a hint notice, which is never signed, is read for its id alone.
func (d *Door) Receive(delivery Delivery) Received {
	if checked := d.Verify(delivery); !checked.Passed() {
		return checked
	}
	if delivery.Route.Signing.Scheme == signing.SchemeHint {
		return hinted(delivery)
	}
	return verified(delivery)
}

// Verify checks a signed delivery before anything reads it: the source's bucket, the signature and timestamp over the
// raw bytes, then a token spent, which only a verified delivery spends. A hint delivery is never signed, so it skips
// the signature and still spends its token. The answers of an approval channel are checked here too.
func (d *Door) Verify(delivery Delivery) Received {
	route, signed := delivery.Route, delivery.Route.Signing
	if over, refusedNow := d.overLimit(route, delivery.Now, false); refusedNow {
		return over
	}
	if signed.Scheme != signing.SchemeHint {
		if checked := d.signature(delivery); !checked.Passed() {
			return checked
		}
	}
	if over, refusedNow := d.overLimit(route, delivery.Now, true); refusedNow {
		return over
	}
	return Received{}
}

// signature checks a delivery's signature and timestamp over its raw bytes with the secret its route names.
func (d *Door) signature(delivery Delivery) Received {
	signed := delivery.Route.Signing
	secret := delivery.Env(signed.Secret)
	if secret == "" && signed.Scheme == signing.SchemeEd25519 {
		secret = signed.PublicKey
	}
	if secret == "" {
		return turnedAway(http.StatusServiceUnavailable, Unset(signed.Secret), reasonSecretUnset)
	}
	method, address := d.requestLine(delivery.Request)
	err := signing.Verify(signing.Request{
		Scheme: signed.Scheme, Secret: secret, Previous: Previous(delivery.Env, signed.Secret, delivery.Now),
		Header: delivery.Header, Body: delivery.Body, Now: delivery.Now,
		Method: method, URL: address, Keys: delivery.Keys,
		Tolerance: time.Duration(signed.Tolerance) * time.Second,
		Headers: signing.Headers{
			Signature: signed.SignatureHeader, Timestamp: signed.TimestampHeader, Encoding: signed.Encoding,
			Algorithm: signed.Algorithm, Prefix: signed.Prefix, Unstamped: signed.Timestamp != nil && !*signed.Timestamp,
			SecretBase64: signed.SecretEncoding == signing.EncodingBase64,
		},
	})
	if err != nil {
		return turnedAway(http.StatusUnauthorized, signing.Refused, reasonUnverified)
	}
	return Received{}
}

// requestLine is the method and the address a delivery was sent to, the address built from the guard's configured
// public address and never from the delivery's Host or forwarding headers.
func (d *Door) requestLine(r *http.Request) (string, string) {
	if r == nil {
		return "", ""
	}
	return r.Method, strings.TrimSuffix(d.Public, "/") + r.URL.RequestURI()
}

func verified(delivery Delivery) Received {
	input, refusal := bodyOf(delivery)
	if !refusal.Passed() {
		return refusal
	}
	if list, isList := input.([]any); isList &&
		(delivery.Route.Signing.Scheme == signing.SchemeHubSpot || delivery.Route.Signing.Items != nil) {
		return batch(delivery.Route.Signing, list)
	}
	fields, _ := input.(map[string]any)
	signed := delivery.Route.Signing
	if !fromAccount(signed, fields) {
		return turnedAway(http.StatusForbidden, OtherAccount, reasonOtherAccount)
	}
	if signed.Scheme == signing.SchemeSlack && fields["type"] == "url_verification" {
		challenge, _ := fields["challenge"].(string)
		return Received{Challenge: challenge}
	}
	if signed.Scheme == signing.SchemeGitHub {
		return gitHub(delivery, fields, input)
	}
	id := idFor(signed.DeliveryID, delivery.Header.Get, fields)
	if id == "" {
		return turnedAway(http.StatusBadRequest, NoDeliveryID, reasonNoDeliveryID)
	}
	return keyedBy(signed.DeliveryID, Received{DeliveryID: id, Input: input})
}

// keyedBy has a delivery whose id is built from a body field and a header compared by that id, not its raw body.
func keyedBy(at entries.DeliveryID, got Received) Received {
	if composite(at) {
		got.keyed = []byte(got.DeliveryID)
	}
	return got
}

// batch reads a JSON array of events on a hubspot-v3 route, as HubSpot posts them, or the events a route's signing
// lists from a nested body: each event carries its id and its account, a repeated id counts once, and the delivery's
// id is the ids joined. The run gets the events, each once. Any other route reads an array body as before. More than
// MaxEvents is refused whole, and a nested body that lists none is answered and starts nothing.
func batch(signed *entries.Signing, list []any) Received {
	if len(list) > MaxEvents {
		return turnedAway(http.StatusRequestEntityTooLarge, TooManyEvents, reasonOverCap)
	}
	if len(list) == 0 && signed.Items != nil {
		return Received{Dropped: DroppedNoItems}
	}
	seen, ids, events := map[string]bool{}, []string{}, []any{}
	for _, item := range list {
		event, _ := item.(map[string]any)
		id := idFor(signed.DeliveryID, func(string) string { return "" }, event)
		if id == "" {
			return turnedAway(http.StatusBadRequest, NoEvents, reasonEventNoID)
		}
		if !fromAccount(signed, event) {
			return turnedAway(http.StatusForbidden, OtherAccount, reasonOtherAccount)
		}
		if !seen[id] {
			seen[id], ids, events = true, append(ids, id), append(events, event)
		}
	}
	if len(ids) == 0 {
		return turnedAway(http.StatusBadRequest, NoEvents, reasonNoEvent)
	}
	return Received{DeliveryID: strings.Join(ids, ","), Input: map[string]any{"events": events}}
}

// fromAccount says whether an event names its connection's account. A hubspot-v3 or ed25519 route holding no account
// refuses every event, as one vendor key signs the events of every account that installs the app.
func fromAccount(signed *entries.Signing, event map[string]any) bool {
	if signed.Account == nil {
		return signed.Scheme != signing.SchemeHubSpot && signed.Scheme != signing.SchemeEd25519
	}
	return idOf(fieldAt(event, signed.Account.Field)) == signed.Account.ID
}

func idOf(value any) string {
	switch held := value.(type) {
	case string:
		return held
	case float64:
		return strconv.FormatFloat(held, 'f', -1, 64)
	default:
		return ""
	}
}

// WebhookActor is who a webhook run records as its starter: the system, as webhook:<source>.
func WebhookActor(route entries.Route) events.Actor {
	return events.Actor{Kind: events.ActorSystem, Name: "webhook:" + route.Source}
}

// The suffixes of the env keys a rotation reads beside a connection's signing secret: the secret it replaced, and the
// end of the window that secret is still taken in.
const (
	PreviousSuffix = "_PREVIOUS"
	UntilSuffix    = "_PREVIOUS_UNTIL"
)

// Previous is the secret a rotation replaced, read from <key>_PREVIOUS beside the connection's own key, so a previous
// secret only ever verifies its own connection's deliveries. It is taken until <key>_PREVIOUS_UNTIL, a date or an
// RFC 3339 time, passes, and with no end date until it is unset. An end date that does not read ends the window now.
func Previous(env func(string) string, key string, now time.Time) string {
	if key == "" {
		return ""
	}
	previous := env(key + PreviousSuffix)
	until := env(key + UntilSuffix)
	if previous == "" || until == "" {
		return previous
	}
	end, ok := EndOf(until)
	if !ok || !now.Before(end) {
		return ""
	}
	return previous
}

// EndOf reads a rotation's end: an RFC 3339 time, or a date, which ends at the start of that day in UTC.
func EndOf(text string) (time.Time, bool) {
	if at, err := time.Parse(time.RFC3339, text); err == nil {
		return at, true
	}
	at, err := time.Parse(time.DateOnly, text)
	return at, err == nil
}
