package entries

import (
	"encoding/json"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/schema"
)

// EventType is where a delivery's event names its type: a top-level field or a header, then an action field joined
// with a dot when one is named, with the vendor's prefix taken off. Present and Absent, when named, are the types of
// an event whose field holds a value and of one whose field is missing, and the field's value is not the type.
type EventType struct {
	Field   string `json:"field,omitempty"`
	Header  string `json:"header,omitempty"`
	Action  string `json:"action,omitempty"`
	Prefix  string `json:"prefix,omitempty"`
	Present string `json:"present,omitempty"`
	Absent  string `json:"absent,omitempty"`
}

// EventTime is the top-level field that says when an event happened, in ms or s since 1970, or as an ISO 8601 time.
type EventTime struct {
	Field string `json:"field"`
	Unit  string `json:"unit"`
}

// Events is how a verified delivery splits into events, and the events a route subscribes to with their shapes.
type Events struct {
	Type       EventType                  `json:"type"`
	ID         DeliveryID                 `json:"id"`
	OccurredAt *EventTime                 `json:"occurredAt,omitempty"`
	On         map[string]json.RawMessage `json:"on"`
	shapes     map[string]*schema.Schema
}

// Shape is the compiled shape of an event the route subscribes to, and whether it subscribes to it.
func (e *Events) Shape(event string) (*schema.Schema, bool) {
	shape, ok := e.shapes[event]
	return shape, ok
}

// compileShapes compiles the shape of every subscribed event once, when the table is read.
func compileShapes(table *Table) error {
	for i := range table.Routes {
		events := table.Routes[i].Events
		if events == nil {
			continue
		}
		events.shapes = map[string]*schema.Schema{}
		for name, raw := range events.On {
			compiled, err := schema.Compile("", raw)
			if err != nil {
				return fmt.Errorf("%w: the shape of the event %s does not compile: %w", ErrInvalid, name, err)
			}
			events.shapes[name] = compiled
		}
	}
	return nil
}

// oneSigner refuses two webhook routes on one address signed differently, as one signature check answers for both.
func oneSigner(table Table) error {
	first := map[string]*Signing{}
	for _, route := range table.Routes {
		if route.Kind != KindWebhook {
			continue
		}
		key := PathKey(route.Address)
		earlier, seen := first[key]
		if seen && earlier.Connection != route.Signing.Connection {
			return fmt.Errorf("%w: the webhooks at %s are signed by %s and %s. Sign the webhooks of one source "+
				"with one connection and build again", ErrInvalid, route.Address, earlier.Connection,
				route.Signing.Connection)
		}
		first[key] = route.Signing
	}
	return nil
}

// Webhooks gives every webhook route at a path, in order: the routes a delivery to it may start.
func (t *Table) Webhooks(path string) []Route {
	key := PathKey(path)
	var found []Route
	for _, route := range t.Routes {
		if route.Kind == KindWebhook && PathKey(route.Address) == key {
			found = append(found, route)
		}
	}
	return found
}
