package door

import (
	"net/http"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/signing"
)

const (
	happened   = "2026-11-14T08:30:00Z"
	arrived    = "2026-11-15T09:00:00Z"
	fromNumber = "2026-11-03T10:00:00Z"
	opened     = "issues.opened"
	action     = "action"
	when       = "time"
	verb       = "opened"
)

func TestAC56TheRunInputCarriesWhenTheEventHappenedAndExtraFieldsStayOnIt(t *testing.T) {
	body := map[string]any{
		"id": "e1", when: happened, "extra": "kept", "ms": 1793700000000.0,
		"s": 1793700000.0,
	}
	cases := []struct {
		at   *entries.EventTime
		want string
	}{
		{&entries.EventTime{Field: when, Unit: "iso"}, happened},
		{&entries.EventTime{Field: "ms", Unit: "ms"}, fromNumber},
		{&entries.EventTime{Field: "s", Unit: "s"}, fromNumber},
		{&entries.EventTime{Field: when, Unit: "ms"}, arrived},
		{&entries.EventTime{Field: "ms", Unit: "iso"}, arrived},
		{&entries.EventTime{Field: "absent", Unit: "s"}, arrived},
		{nil, arrived},
	}
	for _, one := range cases {
		if got := occurredAt(one.at, body, time.Date(2026, 11, 15, 9, 0, 0, 0, time.UTC)); got != one.want {
			t.Errorf("%+v: got %s, want %s", one.at, got, one.want)
		}
	}
	route := entries.Route{Signing: &entries.Signing{Scheme: signing.SchemeHMAC}}
	input := inputOf(route, Event{Type: "ticket.created", ID: "e1", Body: body, OccurredAt: happened})
	if input["occurredAt"] != happened || input["event"].(map[string]any)["extra"] != "kept" {
		t.Errorf("got %v, want the event with its extra field and its time", input)
	}
}

func TestAC55AGitHubEventRunGetsItsEventAndPayloadAndTypesAreReadAsDeclared(t *testing.T) {
	header := http.Header{}
	header.Set("X-GitHub-Event", "issues")
	byHeader := entries.EventType{Header: "X-GitHub-Event", Action: action}
	cases := []struct {
		at   entries.EventType
		body map[string]any
		want string
	}{
		{byHeader, map[string]any{action: verb}, opened},
		{byHeader, map[string]any{}, "issues"},
		{
			entries.EventType{Field: "type", Prefix: "zen:event-type:"},
			map[string]any{"type": "zen:event-type:ticket.created"},
			"ticket.created",
		},
		{entries.EventType{Field: "subscriptionType"}, map[string]any{"subscriptionType": "deal.creation"}, "deal.creation"},
	}
	for _, one := range cases {
		if got := typeOf(header, one.at, one.body); got != one.want {
			t.Errorf("%+v: got %q, want %q", one.at, got, one.want)
		}
	}
	route := entries.Route{Signing: &entries.Signing{Scheme: signing.SchemeGitHub}}
	payload := map[string]any{action: verb}
	input := inputOf(route, Event{Type: opened, Body: payload, OccurredAt: arrived})
	if input["event"] != opened || input["payload"].(map[string]any)[action] != verb {
		t.Errorf("got %v, want {event, payload}", input)
	}
}
