package server_test

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/signing"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const (
	crmPath   = "/webhooks/crm"
	crmValue  = "fake-crm-client-secret"
	crmPublic = "https://guard.example.com"
	leadInput = `"input":{"type":"object","required":["event","occurredAt"],"additionalProperties":false,` +
		`"properties":{"event":{"type":"object"},"occurredAt":{"type":"string"}}},`
)

func eventPlan(agent, input string) []byte {
	return []byte(`{"plan":1,"agent":"` + agent + `","version":"1.0.0","captureContent":true,` + input +
		`"steps":[{"id":"a","kind":"code"}]}`)
}

// eventSite is a guard routing the events example's /webhooks/crm: two routes subscribed to contact.creation and a
// plain route, each to an agent of one code step.
type eventSite struct {
	*hookSite
}

func newEventSite(t *testing.T, change ...func(*server.Options)) *eventSite {
	t.Helper()
	data, err := os.ReadFile("../../../packages/contract/examples/entries/events.json")
	if err != nil {
		t.Fatal(err)
	}
	source := entries.NewSource("")
	table, err := entries.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	source.Set(table)
	e := &eventSite{hookSite: &hookSite{
		clock: &pinnedClock{at: time.Date(2026, 11, 15, 9, 0, 0, 0, time.UTC)}, log: &bytes.Buffer{},
		env: map[string]string{"CRM_CLIENT_SECRET": crmValue},
	}}
	var mu sync.Mutex
	e.site = newSiteWith(t, func(options *server.Options) {
		options.Entries, options.Clock = source, e.clock
		options.Logger = slog.New(slog.NewTextHandler(lockedWriter{mu: &mu, w: e.log}, nil))
		options.Env = func(key string) string { return e.env[key] }
		options.Door = &door.Door{Keys: keys.NewStore(""), Limiter: door.NewLimiter(), Public: crmPublic}
		options.Plans = server.NewPlans(fstest.MapFS{
			"deal-watch.json": {Data: eventPlan("deal-watch", "")},
			"follow-up.json":  {Data: eventPlan("follow-up", leadInput)},
			"lead-log.json":   {Data: eventPlan("lead-log", "")},
			"triage.json":     {Data: eventPlan("ticket-triage", `"input":{"type":"object","required":["ticket"]},`)},
		}, options.Engine.Check)
		if err := options.Plans.Reload(); err != nil {
			t.Fatal(err)
		}
		for _, one := range change {
			one(options)
		}
	})
	return e
}

func (e *eventSite) deliver(body string) answer {
	e.t.Helper()
	stamp := strconv.FormatInt(e.clock.Now().UnixMilli(), 10)
	mac := hmac.New(sha256.New, []byte(crmValue))
	mac.Write([]byte(http.MethodPost + crmPublic + crmPath + body + stamp))
	return e.post(crmPath, body, map[string]string{
		signing.HubSpotTimestampHeader: stamp,
		signing.HubSpotSignatureHeader: base64.StdEncoding.EncodeToString(mac.Sum(nil)),
	})
}

func contactEvents(kind string, ids ...int) string {
	items := make([]string, 0, len(ids))
	for _, id := range ids {
		items = append(items, `{"eventId":`+strconv.Itoa(id)+`,"portalId":4001,"subscriptionType":"`+kind+
			`","objectId":`+strconv.Itoa(500+id)+`,"occurredAt":1793700000000,"attemptNumber":0}`)
	}
	return "[" + strings.Join(items, ",") + "]"
}

func runIDs(t *testing.T, body string) []string {
	t.Helper()
	var got struct {
		RunIDs []string `json:"runIds"`
	}
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("reading %s: %v", body, err)
	}
	return got.RunIDs
}

func (e *eventSite) inputsOf(agent string) []map[string]any {
	e.t.Helper()
	e.engine.Wait()
	runs, err := e.store.Runs("")
	if err != nil {
		e.t.Fatal(err)
	}
	var inputs []map[string]any
	for _, run := range runs {
		if run.Agent == agent {
			for _, event := range e.events(run.ID) {
				if input, started := event.Input.(map[string]any); started && event.Type == events.TypeRunStarted {
					inputs = append(inputs, input)
				}
			}
		}
	}
	return inputs
}

func TestAC45AC57ThreeEventsStartARunEachPerSubscribedRouteAndThePlainRouteKeepsItsEvents(t *testing.T) {
	e := newEventSite(t)
	got := e.deliver(contactEvents("contact.creation", 1, 2, 3))
	if got.status != http.StatusAccepted || len(runIDs(t, got.body)) != 7 {
		t.Fatalf("got %d %s, want 202 with seven runs", got.status, got.body)
	}
	if follow := e.inputsOf("follow-up"); len(follow) != 3 || follow[0]["occurredAt"] != "2026-11-03T10:00:00Z" {
		t.Errorf("follow-up got %v, want three runs with when each happened", follow)
	}
	if deals := e.inputsOf("deal-watch"); len(deals) != 3 {
		t.Errorf("deal-watch got %d runs", len(deals))
	}
	plain := e.inputsOf("lead-log")
	if listed, _ := plain[0]["events"].([]any); len(plain) != 1 || len(listed) != 3 {
		t.Errorf("the plain route got %v, want one run with its {events}", plain)
	}
}

func TestAC46AReplayedDeliveryStartsNothingAndAnswersTheFirstRunIDsMarkedReplayed(t *testing.T) {
	e := newEventSite(t)
	first := e.deliver(contactEvents("contact.creation", 1, 2, 3))
	e.clock.move(time.Minute)
	again := e.deliver(contactEvents("contact.creation", 1, 2, 3))
	if again.status != http.StatusAccepted || again.body != first.body || again.header.Get(door.Replayed) != "true" {
		t.Errorf("the replay got %d %s, want the first answer %s marked replayed", again.status, again.body, first.body)
	}
	if e.runCount() != 7 {
		t.Errorf("the replay started runs: %d in all", e.runCount())
	}
}

func TestAC48OneNewEventInAReplayStartsOneRunPerRouteAndTwoAtOnceStartNothingExtra(t *testing.T) {
	e := newEventSite(t)
	var group sync.WaitGroup
	for range 2 {
		group.Go(func() { e.deliver(contactEvents("contact.creation", 1, 2, 3)) })
	}
	group.Wait()
	if e.runCount() != 7 {
		t.Fatalf("two identical deliveries at once started %d runs, want 7", e.runCount())
	}
	grown := e.deliver(contactEvents("contact.creation", 1, 2, 3, 4))
	if e.runCount() != 10 || grown.header.Get(door.Replayed) != "" {
		t.Errorf("one new event started %d runs in all, want 10", e.runCount())
	}
}

func TestAC50AMalformedOrUnsubscribedEventIsLoggedAndADeliveryNoRouteTakesIs200(t *testing.T) {
	e := newEventSite(t)
	body := strings.Replace(contactEvents("contact.creation", 1, 2), `,"objectId":502`, "", 1)
	body = strings.TrimSuffix(body, "]") + "," + strings.TrimPrefix(contactEvents("deal.creation", 3), "[")
	got := e.deliver(body)
	if got.status != http.StatusAccepted || len(runIDs(t, got.body)) != 3 {
		t.Fatalf("got %d %s, want 202 with the runs of event 1 and the plain route", got.status, got.body)
	}
	logged := e.log.String()
	for _, want := range []string{"type=contact.creation reason=", `type="not subscribed" reason=`} {
		if !strings.Contains(logged, want) {
			t.Errorf("the log does not name %s: %s", want, logged)
		}
	}
	e.env["HELPDESK_WEBHOOK_SECRET"] = hookValue
	ticket := `{"id":"z1","type":"zen:event-type:ticket.deleted","time":"2026-11-15T08:00:00Z","detail":{}}`
	stamp := e.clock.Now().Format(time.RFC3339)
	none := e.post("/webhooks/helpdesk", ticket, map[string]string{
		"X-Zendesk-Webhook-Signature": zendeskSignature(hookValue, stamp, ticket), signing.DefaultTimestampHeader: stamp,
	})
	if none.status != http.StatusOK || len(runIDs(t, none.body)) != 0 || e.runCount() != 3 {
		t.Errorf("a delivery no route subscribes to got %d %s", none.status, none.body)
	}
	created := strings.Replace(ticket, "ticket.deleted", "ticket.created", 1)
	refused := e.post("/webhooks/helpdesk", created, map[string]string{
		"X-Zendesk-Webhook-Signature": zendeskSignature(hookValue, stamp, created), signing.DefaultTimestampHeader: stamp,
	})
	if refused.status != http.StatusOK || !strings.Contains(e.log.String(), door.SkippedRefused) {
		t.Errorf("an event the agent's input refuses got %d %s", refused.status, refused.body)
	}
}

func TestAC51AC53AnOversizedOrAlteredDeliveryStartsNoRun(t *testing.T) {
	e := newEventSite(t)
	ids := make([]int, 101)
	for i := range ids {
		ids[i] = i + 1
	}
	if got := e.deliver(contactEvents("contact.creation", ids...)); got.status != http.StatusRequestEntityTooLarge {
		t.Errorf("101 events got %d %s, want 413", got.status, got.body)
	}
	stamp := strconv.FormatInt(e.clock.Now().UnixMilli(), 10)
	mac := hmac.New(sha256.New, []byte(crmValue))
	mac.Write([]byte(http.MethodPost + crmPublic + crmPath + contactEvents("contact.creation", 1) + stamp))
	altered := e.post(crmPath, contactEvents("contact.creation", 9), map[string]string{
		signing.HubSpotTimestampHeader: stamp,
		signing.HubSpotSignatureHeader: base64.StdEncoding.EncodeToString(mac.Sum(nil)),
	})
	if altered.status != http.StatusUnauthorized {
		t.Errorf("an altered body got %d", altered.status)
	}
	e.noRunNoRecordNoEvent("an oversized or altered delivery")
}

// failingClaims refuses every claim of one key while failing is set, as a store that did not answer.
type failingClaims struct {
	store.Store
	key     string
	failing atomic.Bool
}

func (f *failingClaims) ClaimRepeat(claim store.Repeat, now time.Time) (store.Repeat, bool, error) {
	if f.failing.Load() && claim.Key == f.key {
		return store.Repeat{}, false, errors.New("the store did not answer")
	}
	return f.Store.ClaimRepeat(claim, now)
}

func TestAC49ARunThatCannotBeRecordedAnswers503AndTheResendStartsOnlyTheMissingRuns(t *testing.T) {
	var claims *failingClaims
	e := newEventSite(t, func(options *server.Options) {
		claims = &failingClaims{Store: options.Store, key: "2"}
		claims.failing.Store(true)
		options.Door.Repeats = door.NewRepeats(claims)
	})
	first := e.deliver(contactEvents("contact.creation", 1, 2, 3))
	if first.status != http.StatusServiceUnavailable || sentenceOf(door.Resend) != first.body || e.runCount() != 5 {
		t.Fatalf("got %d %s with %d runs, want 503 and the other five started", first.status, first.body, e.runCount())
	}
	claims.failing.Store(false)
	e.clock.move(time.Minute)
	resent := e.deliver(contactEvents("contact.creation", 1, 2, 3))
	if resent.status != http.StatusAccepted || len(runIDs(t, resent.body)) != 7 || e.runCount() != 7 {
		t.Errorf("the resend got %d %s with %d runs, want only the two missing started", resent.status, resent.body,
			e.runCount())
	}
}
