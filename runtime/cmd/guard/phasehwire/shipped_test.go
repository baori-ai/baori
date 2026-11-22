package phasehwire_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/guard/phasehwire"
	"github.com/baori-ai/baori/runtime/internal/brain/inputs"
	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/learning"
)

// frontDoor is the webhook door: it passes a delivery, or refuses it as a bad signature would.
type frontDoor struct{ refuse bool }

func (f frontDoor) Receive(door.Delivery) door.Received {
	if f.refuse {
		return door.Received{Verdict: door.Verdict{Status: http.StatusUnauthorized, Sentence: "the signature is wrong"}}
	}
	return door.Received{}
}

// shippedJira is the shipped route of the jira ticket connection.
const shippedJira = "/api/learning/shipped/jira"

func onJira(_ *guard, in *phasehwire.Inputs) {
	connection := jira
	in.Learning.Tickets = &connection
}

func jiraRoute(connection string) (entries.Route, bool) {
	return entries.Route{Kind: entries.KindWebhook}, connection == jira || connection == "slack"
}

func doneDelivery(lesson string) string {
	body, _ := json.Marshal(map[string]any{
		"webhookEvent": "jira:issue_updated",
		"issue": map[string]any{"key": "PROJ-1", "fields": map[string]any{
			"summary": "[" + lesson + "] ask for the order id", "status": map[string]any{"name": "Done"},
		}},
		"changelog": map[string]any{"items": []map[string]any{{
			"field": "status", "fromString": "In Progress",
			"toString": "Done",
		}}},
	})
	return string(body)
}

// TestTheShippedWebhookMarksAnAppliedLessonShipped applies an agent change lesson, then posts its ticket's done
// transition to the shipped route: a delivery the door refuses, a connection that is not the ticket connection and a
// body that is not JSON change nothing, and the signed done transition marks the applied lesson shipped.
func TestTheShippedWebhookMarksAnAppliedLessonShipped(t *testing.T) {
	g := wiredGuard(t, withApprovers(t), onJira)
	g.startMomo(t)
	change := g.propose(t, "prompt", "ticket", "Ask for the order id before the refund step.", refund)
	g.approve(t, change)
	g.settle(t, change)
	g.apply(change)
	open := phasehwire.Mounting{Receiver: frontDoor{}, Route: jiraRoute}
	for name, sent := range map[string]struct {
		path, body string
		m          phasehwire.Mounting
		want       int
	}{
		"not the ticket connection": {"/api/learning/shipped/slack", doneDelivery(change), open, http.StatusNotFound},
		"no route":                  {"/api/learning/shipped/crm", doneDelivery(change), open, http.StatusNotFound},
		"refused by the door": {shippedJira, doneDelivery(change), phasehwire.Mounting{
			Receiver: frontDoor{refuse: true}, Route: jiraRoute,
		}, http.StatusUnauthorized},
		"not JSON": {shippedJira, "{", open, http.StatusBadRequest},
		"too large": {
			shippedJira, strings.Repeat("a", inputs.MaxBody+1), open,
			http.StatusRequestEntityTooLarge,
		},
	} {
		if got := g.serve(http.MethodPost, sent.path, sent.body, sent.m); got.Code != sent.want {
			t.Errorf("%s answered %d, not %d: %s", name, got.Code, sent.want, got.Body)
		}
	}
	if l := g.lesson(t, change); l.State != learning.StateApplied {
		t.Fatalf("the lesson is %s before the done transition", l.State)
	}
	if got := g.serve(http.MethodPost, shippedJira, doneDelivery(change), open); got.Code !=
		http.StatusAccepted {
		t.Fatalf("the done transition answered %d: %s", got.Code, got.Body)
	}
	if l := g.lesson(t, change); l.State != learning.StateShipped {
		t.Fatalf("the lesson is %s after the done transition", l.State)
	}
}
