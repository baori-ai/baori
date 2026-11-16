package door_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/signing"
)

const (
	contactCreation = "contact.creation"
	crmValue        = "fake-crm-client-secret"
	crmPath         = "/webhooks/crm"
	crmAccount      = "4001"
)

func crmRoutes(t *testing.T) []entries.Route {
	t.Helper()
	data, err := os.ReadFile("../../../packages/contract/examples/entries/events.json")
	if err != nil {
		t.Fatal(err)
	}
	table, err := entries.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return table.Webhooks(crmPath)
}

func crmDelivery(t *testing.T, body string) door.Delivery {
	t.Helper()
	stamp := strconv.FormatInt(moment().UnixMilli(), 10)
	mac := hmac.New(sha256.New, []byte(crmValue))
	mac.Write([]byte(http.MethodPost + hubSpotPublic + crmPath + body + stamp))
	header := http.Header{}
	header.Set(signing.HubSpotTimestampHeader, stamp)
	header.Set(signing.HubSpotSignatureHeader, base64.StdEncoding.EncodeToString(mac.Sum(nil)))
	request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "http://guard.local"+crmPath, nil)
	return door.Delivery{
		Route: crmRoutes(t)[0], Header: header, Body: []byte(body), Now: moment(), Request: request,
		Env: func(key string) string {
			if key == "CRM_CLIENT_SECRET" {
				return crmValue
			}
			return ""
		},
	}
}

func crmEvent(id int, kind, extra string) string {
	return `{"eventId":` + strconv.Itoa(id) + `,"portalId":` + crmAccount + `,"subscriptionType":"` + kind +
		`","objectId":` + strconv.Itoa(500+id) + `,"occurredAt":1793700000000` + extra + `}`
}

func crmBatch(ids ...int) string {
	items := make([]string, 0, len(ids))
	for _, id := range ids {
		items = append(items, crmEvent(id, contactCreation, ""))
	}
	return "[" + strings.Join(items, ",") + "]"
}

func manyIDs(count int) []int {
	ids := make([]int, count)
	for i := range ids {
		ids[i] = i + 1
	}
	return ids
}

func receiveCRM(t *testing.T, body string) door.Plan {
	t.Helper()
	return hubSpotDoor(t).ReceiveEvents(crmDelivery(t, body), crmRoutes(t))
}

func TestAC45AC57ThreeEventsPlanARunEachForEverySubscribedRouteAndThePlainRouteKeepsItsEvents(t *testing.T) {
	plan := receiveCRM(t, crmBatch(1, 2, 3, 2))
	if !plan.Passed() || len(plan.Skipped) != 0 {
		t.Fatalf("got %+v", plan)
	}
	if per := perAgent(plan); per["deal-watch"] != 3 || per["follow-up"] != 3 || per["lead-log"] != 1 {
		t.Fatalf("got runs per agent %v, want three for each .on route and one for the plain route", per)
	}
	plainKeepsItsEvents(t, plan.Runs[0])
	first, _ := plan.Runs[1].Input.(map[string]any)
	if body, _ := first["event"].(map[string]any); body["eventId"] != 1.0 || plan.Runs[1].ID != "1" {
		t.Errorf("an event route got %v, want the one event", first)
	}
	if plan.Runs[1].Repeat.Scope == plan.Runs[2].Repeat.Scope {
		t.Error("two routes share one repeat scope, so one would replay the other's run")
	}
}

func perAgent(plan door.Plan) map[string]int {
	per := map[string]int{}
	for _, run := range plan.Runs {
		per[run.Route.Agent]++
	}
	return per
}

func plainKeepsItsEvents(t *testing.T, run door.Planned) {
	t.Helper()
	plain, _ := run.Input.(map[string]any)
	if listed, _ := plain["events"].([]any); run.Route.Agent != "lead-log" || len(listed) != 3 {
		t.Errorf("the plain route got %v, want its {events} input", plain)
	}
}

func TestAC50AMalformedAndAnUnsubscribedEventStartNothingAndAreNamedByTypeAndID(t *testing.T) {
	malformed := `{"eventId":8,"portalId":4001,"subscriptionType":"contact.creation"}`
	body := "[" + crmEvent(7, contactCreation, "") + "," + malformed + "," + crmEvent(9, "deal.creation", "") + "]"
	plan := receiveCRM(t, body)
	if !plan.Passed() {
		t.Fatalf("got %+v", plan)
	}
	want := []door.Skipped{
		{Type: contactCreation, ID: "8", Why: door.SkippedMalformed},
		{Type: contactCreation, ID: "8", Why: door.SkippedMalformed},
		{Type: "deal.creation", ID: "9", Why: door.SkippedUnsubscribed},
	}
	if len(plan.Skipped) != len(want) {
		t.Fatalf("got skipped %+v", plan.Skipped)
	}
	for i, one := range want {
		if plan.Skipped[i] != one {
			t.Errorf("skipped %d is %+v, want %+v", i, plan.Skipped[i], one)
		}
	}
	if len(plan.Runs) != 3 {
		t.Errorf("got %d runs, want the plain route and the two subscribed to event 7", len(plan.Runs))
	}
}

func TestAC51ADeliveryOfMoreThanAHundredEventsIsRefusedWholeWith413(t *testing.T) {
	ids := manyIDs(101)
	plan := receiveCRM(t, crmBatch(ids...))
	if plan.Status != http.StatusRequestEntityTooLarge || plan.Sentence != door.TooManyEvents || len(plan.Runs) != 0 {
		t.Errorf("got %d %q with %d runs, want 413 and none", plan.Status, plan.Sentence, len(plan.Runs))
	}
	if hundred := receiveCRM(t, crmBatch(ids[:100]...)); !hundred.Passed() || len(hundred.Runs) != 201 {
		t.Errorf("a hundred events gave %d %d runs", hundred.Status, len(hundred.Runs))
	}
	plain := hubSpotDoor(t).Receive(hubSpotDelivery(crmBatch(ids...), hubSpotPublic, posted("a")))
	if plain.Status != http.StatusRequestEntityTooLarge || plain.DeliveryID != "" {
		t.Errorf("a plain route took 101 events: %+v", plain)
	}
}

func TestAC53AnAlteredBodyFailsTheSignatureBeforeAnyEventIsSplit(t *testing.T) {
	delivery := crmDelivery(t, crmBatch(1, 2, 3))
	delivery.Body = []byte(crmBatch(1, 2, 4))
	plan := hubSpotDoor(t).ReceiveEvents(delivery, crmRoutes(t))
	if plan.Status != http.StatusUnauthorized || len(plan.Runs) != 0 || len(plan.Skipped) != 0 {
		t.Errorf("got %+v, want 401 with nothing split", plan)
	}
}

func TestADeliveryOnAnEventPathIsRefusedAsAPlainOneIs(t *testing.T) {
	for body, status := range map[string]int{
		"not json":                       http.StatusUnprocessableEntity,
		"[]":                             http.StatusBadRequest,
		`[{"portalId":4001}]`:            http.StatusBadRequest,
		"[" + crmEvent(1, "x", "") + "]": http.StatusAccepted,
		strings.Replace(crmBatch(1), crmAccount, "9", 1): http.StatusForbidden,
		crmEvent(5, contactCreation, ""):                 http.StatusAccepted,
		crmBatch(manyIDs(101)...):                        http.StatusRequestEntityTooLarge,
	} {
		events := crmRoutes(t)[:2]
		plan := hubSpotDoor(t).ReceiveEvents(crmDelivery(t, body), events)
		if got := max(plan.Status, http.StatusAccepted); got != status {
			t.Errorf("%s: got %+v, want %d", body, plan.Received, status)
		}
	}
	plain := hubSpotDoor(t).ReceiveEvents(crmDelivery(t, "not json"), crmRoutes(t)[2:])
	if plain.Status != http.StatusUnprocessableEntity {
		t.Errorf("a plain route on the path took a body that is not JSON: %+v", plain)
	}
	if none := hubSpotDoor(t).ReceiveEvents(crmDelivery(t, crmBatch(1)), crmRoutes(t)[2:]); len(none.Runs) != 1 {
		t.Errorf("a path with only a plain route gave %+v", none)
	}
}

func helpdeskDelivery(t *testing.T, body string, signedAt time.Time) door.Delivery {
	t.Helper()
	data, err := os.ReadFile("../../../packages/contract/examples/entries/events.json")
	if err != nil {
		t.Fatal(err)
	}
	table, err := entries.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	stamp := signedAt.Format(time.RFC3339)
	mac := hmac.New(sha256.New, []byte(crmValue))
	mac.Write([]byte(stamp + body))
	header := http.Header{}
	header.Set(signing.DefaultSignatureHeader, base64.StdEncoding.EncodeToString(mac.Sum(nil)))
	header.Set(signing.DefaultTimestampHeader, stamp)
	return door.Delivery{
		Route: table.Webhooks("/webhooks/helpdesk")[0], Header: header, Body: []byte(body), Now: moment(),
		Env: func(string) string { return crmValue },
	}
}

func TestAC54AStripeHubSpotOrZendeskEventDeliverySignedOverFiveMinutesAgoIsRefused(t *testing.T) {
	late := moment().Add(5*time.Minute + time.Second)
	stripe := stripeDelivery(`{"id":"evt_1","type":"invoice.paid"}`)
	stripe.Now = late
	hubspot := crmDelivery(t, crmBatch(1))
	hubspot.Now = late
	ticket := `{"id":"z1","type":"zen:event-type:ticket.created","time":"2026-11-07T06:00:00Z","detail":{}}`
	zendesk := helpdeskDelivery(t, ticket, moment().Add(-5*time.Minute-time.Second))
	for name, got := range map[string]door.Received{
		"Stripe":     hubSpotDoor(t).Receive(stripe),
		"HubSpot v3": hubSpotDoor(t).ReceiveEvents(hubspot, crmRoutes(t)).Received,
		"Zendesk":    hubSpotDoor(t).ReceiveEvents(zendesk, []entries.Route{zendesk.Route}).Received,
	} {
		if got.Status != http.StatusUnauthorized {
			t.Errorf("%s: a delivery signed over 5 minutes ago got %+v", name, got)
		}
	}
	fresh := helpdeskDelivery(t, ticket, moment())
	if plan := hubSpotDoor(t).ReceiveEvents(fresh, []entries.Route{fresh.Route}); len(plan.Runs) != 1 {
		t.Errorf("a fresh Zendesk event planned %+v", plan)
	}
}
