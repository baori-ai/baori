package door_test

import (
	"encoding/json"
	"net/http"
	"os"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/signing"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

const gitHubEnv = "GITHUB_WEBHOOK_SECRET"

type recordedHook struct {
	Value   string            `json:"signingValue"`
	Body    string            `json:"body"`
	Headers map[string]string `json:"headers"`
}

func recordedHooks(t *testing.T) (recordedHook, recordedHook) {
	t.Helper()
	data, err := os.ReadFile("../signing/testdata/github.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Deliveries []recordedHook `json:"deliveries"`
	}
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	return f.Deliveries[0], f.Deliveries[1]
}

func gitHubRoute(repositories ...string) entries.Route {
	return entries.Route{
		Kind: entries.KindWebhook, Source: "github-issues", Address: "/webhooks/github-issues", Agent: "triage",
		Auth: entries.Auth{Kind: entries.AuthSign, Connection: "github"},
		Signing: &entries.Signing{
			Scheme: signing.SchemeGitHub, Connection: "github", Secret: gitHubEnv, Tolerance: 300,
			DeliveryID: entries.DeliveryID{Header: "X-GitHub-Delivery"},
			Listed:     &entries.Listed{Field: "repository.full_name", Values: repositories},
		},
	}
}

func (r recordedHook) delivery(route entries.Route) door.Delivery {
	header := http.Header{}
	for name, value := range r.Headers {
		header.Set(name, value)
	}
	return door.Delivery{
		Route: route, Header: header, Body: []byte(r.Body), Now: moment(),
		Env: func(key string) string {
			if key == gitHubEnv {
				return r.Value
			}
			return ""
		},
	}
}

func TestAC20ARecordedSignedDeliveryStartsARunWithTheEventAndItsPayload(t *testing.T) {
	issues, _ := recordedHooks(t)
	got := newDoor(t, false).Receive(issues.delivery(gitHubRoute("octo-example/widgets")))
	var payload any
	if err := json.Unmarshal([]byte(issues.Body), &payload); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"event": "issues", "payload": payload}
	if !got.Passed() || got.DeliveryID != issues.Headers["X-GitHub-Delivery"] || !reflect.DeepEqual(got.Input, want) {
		t.Fatalf("got %+v", got)
	}
}

func TestAC20ARedeliveryWithTheSameDeliveryIDWithinThreeDaysStartsNoSecondRun(t *testing.T) {
	issues, _ := recordedHooks(t)
	route := gitHubRoute("octo-example/widgets")
	repeats, started := door.NewRepeats(memory.New()), 0
	start := func() (string, error) { started++; return "run-" + strconv.Itoa(started), nil }
	for _, after := range []time.Duration{0, time.Hour, 72*time.Hour - time.Second} {
		got := newDoor(t, false).Receive(issues.delivery(route))
		call := door.Repeatable{Key: got.DeliveryID, Body: []byte(issues.Body), Now: moment().Add(after)}
		key := door.DeliveryRepeat(route, call)
		answer, err := repeats.Once(key, start)
		if err != nil || answer.RunID != "run-1" {
			t.Fatalf("after %s: got %+v %v", after, answer, err)
		}
	}
	if started != 1 || door.RepeatWindow != 3*24*time.Hour {
		t.Errorf("started %d runs in a window of %s, want one in 3 days", started, door.RepeatWindow)
	}
}

func TestAC20ASignedDeliveryWithNoDeliveryIDIsRefused(t *testing.T) {
	issues, _ := recordedHooks(t)
	delivery := issues.delivery(gitHubRoute("octo-example/widgets"))
	delivery.Header.Del("X-GitHub-Delivery")
	got := newDoor(t, false).Receive(delivery)
	if got.Status != http.StatusBadRequest || got.Sentence != door.NoDeliveryID {
		t.Errorf("got %+v", got)
	}
}

func TestAC21ASignedPingIsAnsweredAndStartsNoRun(t *testing.T) {
	_, ping := recordedHooks(t)
	for _, route := range []entries.Route{gitHubRoute("octo-example/widgets"), gitHubRoute("octo-example/other")} {
		got := newDoor(t, false).Receive(ping.delivery(route))
		if !got.Passed() || got.DeliveryID != "" || got.Input != nil ||
			!reflect.DeepEqual(got.Answer(), map[string]string{"dropped": door.DroppedPing}) {
			t.Errorf("got %+v", got)
		}
	}
}

func TestAC21ASignedDeliveryForARepositoryOutsideTheListIsAnsweredAndStartsNoRun(t *testing.T) {
	issues, _ := recordedHooks(t)
	for _, route := range []entries.Route{gitHubRoute("octo-example/other"), gitHubRoute("widgets")} {
		got := newDoor(t, false).Receive(issues.delivery(route))
		if !got.Passed() || got.DeliveryID != "" || got.Dropped != door.DroppedUnlisted {
			t.Errorf("got %+v", got)
		}
	}
	upper := newDoor(t, false).Receive(issues.delivery(gitHubRoute("Octo-Example/Widgets")))
	if upper.DeliveryID == "" {
		t.Errorf("a listed name in other case was dropped: %+v", upper)
	}
	unlisted := gitHubRoute()
	unlisted.Signing.Listed = nil
	if got := newDoor(t, false).Receive(issues.delivery(unlisted)); got.DeliveryID == "" {
		t.Errorf("a route listing nothing dropped the delivery: %+v", got)
	}
}

func TestAC21AnotherSchemesRouteIgnoresGitHubHeadersAndKeepsItsOwnInputAndAnswer(t *testing.T) {
	delivery := stripeDelivery(`{"id":"evt_fake_2","amount":5}`)
	delivery.Header.Set(door.GitHubEventHeader, "ping")
	got := newDoor(t, false).Receive(delivery)
	want := map[string]any{"id": "evt_fake_2", "amount": float64(5)}
	if !got.Passed() || got.DeliveryID != want["id"] || !reflect.DeepEqual(got.Input, want) {
		t.Errorf("got %+v", got)
	}
	challenge := door.Received{Challenge: "fake-challenge"}
	if !reflect.DeepEqual(challenge.Answer(), map[string]string{"challenge": "fake-challenge"}) {
		t.Errorf("the challenge answer changed: %v", challenge.Answer())
	}
}
