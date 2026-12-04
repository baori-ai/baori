package door

import (
	"net/http"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/signing"
)

// MaxEvents is the most events one delivery may carry. A bigger delivery is refused whole and starts no run.
const MaxEvents = 100

// TooManyEvents is the 413 sentence for a delivery of more than MaxEvents events.
const TooManyEvents = "This delivery carries more than 100 events, so it was refused whole and starts no run. " +
	"Send at most 100 events in one delivery."

// The reasons an event of a verified delivery starts no run, logged with its type and id.
const (
	SkippedUnsubscribed = "no route subscribes to it"
	SkippedMalformed    = "it does not match its declared shape"
	SkippedRefused      = "the agent's input refuses it"
	SkippedOtherBody    = "its id was already used for another event"
)

// The fields of an event's run input.
const (
	inputEvent      = "event"
	inputPayload    = "payload"
	inputOccurredAt = "occurredAt"
)

// Event is one event of a verified delivery: its declared type, its id, its fields and when it happened.
type Event struct {
	Type       string
	ID         string
	Body       map[string]any
	OccurredAt string
}

// Planned is one run a delivery asks for: the route it starts through, its repeat key, its input, and the type and
// id of the event it carries, which a log line names.
type Planned struct {
	Route  entries.Route
	Repeat RepeatKey
	Input  any
	Type   string
	ID     string
}

// Skipped is an event that starts no run, named by its type and id and why.
type Skipped struct {
	Type string
	ID   string
	Why  string
}

// NotSubscribed is the type logged for an event whose type no route on the path declares.
const NotSubscribed = "not subscribed"

// LoggedType is the type a skipped event is logged under: the name the route declares in its events' on, taken from
// the route itself and never from the request, or "not subscribed" when the route declares no such name.
func (s Skipped) LoggedType(route entries.Route) string {
	if route.Events == nil {
		return NotSubscribed
	}
	for declared := range route.Events.On {
		if declared == s.Type {
			return declared
		}
	}
	return NotSubscribed
}

// Plan is the door's answer to a delivery on a path with routes subscribed to events: a refusal, or the runs it asks
// for and the events that start none.
type Plan struct {
	Received
	Runs    []Planned
	Skipped []Skipped
}

// Evented says whether a route subscribes to events with .on.
func Evented(route entries.Route) bool {
	return route.Events != nil
}

// ReceiveEvents checks a delivery to a path whose routes share one signing connection, the first route signing for
// all. Nothing is split before the signature verifies. A route with no .on gets the delivery as a plain route does;
// each event goes to every route subscribed to its type, checked against the shape that route holds.
func (d *Door) ReceiveEvents(delivery Delivery, routes []entries.Route) Plan {
	if checked := d.Verify(delivery); !checked.Passed() {
		return Plan{Received: checked}
	}
	plan := Plan{}
	var spec *entries.Events
	for _, route := range routes {
		if Evented(route) {
			spec = route.Events
			continue
		}
		plain := delivery
		plain.Route = route
		got := verified(plain)
		if !got.Passed() {
			return Plan{Received: got}
		}
		if got.DeliveryID != "" {
			plan.Runs = append(plan.Runs, Planned{
				Route: route, Input: got.Input, ID: got.DeliveryID,
				Repeat: DeliveryRepeat(route, Repeatable{Key: got.DeliveryID, Body: delivery.Body, Now: delivery.Now}),
			})
		}
	}
	if spec == nil {
		return plan
	}
	found, refusal := split(delivery, spec)
	if !refusal.Passed() {
		return Plan{Received: refusal}
	}
	for _, event := range found {
		plan.route(event, routes, delivery.Now)
	}
	return plan
}

func (p *Plan) route(event Event, routes []entries.Route, now time.Time) {
	subscribed := false
	for _, route := range routes {
		if !Evented(route) {
			continue
		}
		shape, ok := route.Events.Shape(event.Type)
		if !ok {
			continue
		}
		subscribed = true
		if len(shape.Validate(event.Body)) > 0 {
			p.Skipped = append(p.Skipped, Skipped{Type: event.Type, ID: event.ID, Why: SkippedMalformed})
			continue
		}
		p.Runs = append(p.Runs, Planned{
			Route: route, Repeat: EventRepeat(route, event, now),
			Input: inputOf(route, event), Type: event.Type, ID: event.ID,
		})
	}
	if !subscribed {
		p.Skipped = append(p.Skipped, Skipped{Type: event.Type, ID: event.ID, Why: SkippedUnsubscribed})
	}
}

// split reads a verified delivery as its events: an array body as one event per item, any other body as one event.
// More than MaxEvents is refused whole, an event from another account refuses the delivery, an event with no id
// refuses it as a plain delivery with no id is, and an id seen twice counts once.
func split(delivery Delivery, spec *entries.Events) ([]Event, Received) {
	items, refusal := eventItems(delivery)
	if !refusal.Passed() {
		return nil, refusal
	}
	if len(items) == 0 && delivery.Route.Signing.Items != nil {
		return nil, Received{}
	}
	seen, found := map[string]bool{}, []Event{}
	for _, item := range items {
		body, _ := item.(map[string]any)
		if !fromAccount(delivery.Route.Signing, body) {
			return nil, turnedAway(http.StatusForbidden, OtherAccount, reasonOtherAccount)
		}
		event := eventOf(delivery, spec, body)
		if event.ID == "" {
			return nil, turnedAway(http.StatusBadRequest, NoEvents, reasonEventNoID)
		}
		if !seen[event.ID] {
			seen[event.ID], found = true, append(found, event)
		}
	}
	if len(found) == 0 {
		return nil, turnedAway(http.StatusBadRequest, NoEvents, reasonNoEvent)
	}
	return found, Received{}
}

// eventItems reads a verified delivery's body as its items: an array as one item each, any other body as one item.
// More than MaxEvents is refused whole.
func eventItems(delivery Delivery) ([]any, Received) {
	input, refusal := bodyOf(delivery)
	if !refusal.Passed() {
		return nil, refusal
	}
	items, isList := input.([]any)
	if !isList {
		items = []any{input}
	}
	if len(items) > MaxEvents {
		return nil, turnedAway(http.StatusRequestEntityTooLarge, TooManyEvents, reasonOverCap)
	}
	return items, Received{}
}

func eventOf(delivery Delivery, spec *entries.Events, body map[string]any) Event {
	return Event{
		Type: typeOf(delivery.Header, spec.Type, body), ID: idFor(spec.ID, delivery.Header.Get, body), Body: body,
		OccurredAt: occurredAt(spec.OccurredAt, body, delivery.Now),
	}
}

// typeOf is an event's declared type: its field or header with the vendor's prefix taken off, then its action
// joined with a dot when the delivery names one. A type named for a present or absent field is that name.
func typeOf(header http.Header, at entries.EventType, body map[string]any) string {
	if at.Present != "" || at.Absent != "" {
		if holds(body[at.Field]) {
			return at.Present
		}
		return at.Absent
	}
	name := header.Get(at.Header)
	if at.Field != "" {
		name = idOf(body[at.Field])
	}
	name = strings.TrimPrefix(name, at.Prefix)
	if action := idOf(body[at.Action]); at.Action != "" && action != "" {
		name += "." + action
	}
	return name
}

// holds says whether a field the type is named by is present: a text or number, or an object with a field, as
// Telegram's update holds edited_message for an edit and message for a new message.
func holds(value any) bool {
	if object, ok := value.(map[string]any); ok {
		return len(object) > 0
	}
	return idOf(value) != ""
}

// occurredAt is when an event happened as an RFC 3339 time in UTC: its declared field read in its unit, or the time
// the delivery came when it names none.
func occurredAt(at *entries.EventTime, body map[string]any, received time.Time) string {
	when := received
	if at != nil {
		if read, ok := timeOf(body[at.Field], at.Unit); ok {
			when = read
		}
	}
	return when.UTC().Format(time.RFC3339Nano)
}

func timeOf(value any, unit string) (time.Time, bool) {
	switch held := value.(type) {
	case float64:
		if unit == "s" {
			return time.Unix(int64(held), 0), true
		}
		return time.UnixMilli(int64(held)), unit == "ms"
	case string:
		read, err := time.Parse(time.RFC3339Nano, held)
		return read, err == nil && unit == "iso"
	default:
		return time.Time{}, false
	}
}

// inputOf is the run input of one event: a GitHub run gets the event's type and its payload, as a plain GitHub route
// does, and any other gets the event itself; both carry when it happened.
func inputOf(route entries.Route, event Event) map[string]any {
	if route.Signing.Scheme == signing.SchemeGitHub {
		return map[string]any{inputEvent: event.Type, inputPayload: event.Body, inputOccurredAt: event.OccurredAt}
	}
	return map[string]any{inputEvent: event.Body, inputOccurredAt: event.OccurredAt}
}
