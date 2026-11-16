package entries_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/entries"
)

const eventsExample = "../../../packages/contract/examples/entries/events.json"

func TestAC57RoutesOnOneSourceAreFoundTogetherWithTheirSubscribedShapes(t *testing.T) {
	table, err := entries.Parse(read(t, eventsExample))
	if err != nil {
		t.Fatalf("parsing the events example: %v", err)
	}
	routes := table.Webhooks("/webhooks/crm/")
	if len(routes) != 3 {
		t.Fatalf("got %d routes at /webhooks/crm, want 3", len(routes))
	}
	if routes[2].Events != nil {
		t.Error("the plain route has events")
	}
	shape, ok := routes[1].Events.Shape("contact.creation")
	if !ok || len(shape.Validate(map[string]any{"eventId": 1.0, "objectId": 2.0, "extra": "x"})) != 0 {
		t.Error("the subscribed shape refused an event with an extra field")
	}
	if len(shape.Validate(map[string]any{"eventId": 1.0})) == 0 {
		t.Error("the shape let an event with no objectId through")
	}
	if _, ok := routes[1].Events.Shape("contact.propertyChange"); ok {
		t.Error("a route answered for an event it does not subscribe to")
	}
	if got := table.Webhooks("/webhooks/nowhere"); len(got) != 0 {
		t.Errorf("got %d routes at an unrouted path", len(got))
	}
}

func TestWebhooksOnOneSourceSignedByTwoConnectionsAreRefusedAtLoad(t *testing.T) {
	text := string(read(t, eventsExample))
	other := strings.Replace(text, `"connection": "crm"`, `"connection": "crm-two"`, 2)
	if _, err := entries.Parse([]byte(other)); !errors.Is(err, entries.ErrInvalid) {
		t.Fatalf("got %v, want ErrInvalid for two signers on one source", err)
	}
}

func TestAnEventShapeThatDoesNotCompileIsRefusedAtLoad(t *testing.T) {
	text := string(read(t, eventsExample))
	broken := strings.Replace(text, `"type": "integer"`, `"type": "whole"`, 1)
	if broken == text {
		t.Fatal("the example changed shape, so the test did not break it")
	}
	if _, err := entries.Parse([]byte(broken)); !errors.Is(err, entries.ErrInvalid) {
		t.Fatalf("got %v, want ErrInvalid for a shape that does not compile", err)
	}
}
