package tickets_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/learning/tickets"
)

func webhook(event, from, to, summary string, labels []string) []byte {
	return webhookOf("PROJ-9", event, from, to, summary, labels)
}

func webhookOf(key, event, from, to, summary string, labels []string) []byte {
	category := "indeterminate"
	if to == "Done" || to == "Finished" || to == "Shipped to prod" {
		category = "done"
	}
	status := map[string]any{"name": to, "statusCategory": map[string]any{keyField: category}}
	fields := map[string]any{"summary": summary, "labels": labels, "status": status}
	body, _ := json.Marshal(map[string]any{
		"webhookEvent": event,
		"issue":        map[string]any{keyField: key, "fields": fields},
		"changelog":    map[string]any{"items": []map[string]any{{"field": "status", "fromString": from, "toString": to}}},
	})
	return body
}

// @obligation AC-79
// TestTheWebhookIsMatchedByLabelSummaryOrKeyAndOtherDeliveriesAreIgnored covers each way a ticket is matched and each
// delivery that is not a ship.
func TestTheWebhookIsMatchedByLabelSummaryOrKeyAndOtherDeliveriesAreIgnored(t *testing.T) {
	o, store, _ := outbox(t, &jira{})
	if _, err := o.Send(context.Background(), "t", lessonID); err != nil {
		t.Fatal(err)
	}
	hook := tickets.Hook{Lessons: o.Lessons, Store: store, Connection: jiraConn, Done: []string{"shipped to prod"}}
	ctx := context.Background()
	checkIgnoredDeliveries(t, hook)
	noLesson := webhook("jira:issue_updated", "To Do", "Done", "Fix the footer", nil)
	if got, _ := hook.Receive(ctx, "t", noLesson); got.Ignored != tickets.IgnoredNotMomo {
		t.Errorf("an issue with no lesson gave %+v", got)
	}
	shipped := webhookOf(firstKey, "jira:issue_updated", "To Do", "Shipped to prod", "Fix the footer", nil)
	byKey, err := hook.Receive(ctx, "t", shipped)
	if err != nil || !byKey.Shipped || byKey.Lesson != lessonID {
		t.Errorf("a ticket matched by its key gave %+v %v", byKey, err)
	}
	if _, err := hook.Receive(ctx, "t", []byte("{")); err == nil {
		t.Error("a body that is not JSON was taken")
	}
}

// checkIgnoredDeliveries finds each delivery that is not a ship passed over without a ship, with its reason.
func checkIgnoredDeliveries(t *testing.T, hook tickets.Hook) {
	t.Helper()
	cases := map[string]struct {
		body []byte
		want string
	}{
		"not an update": {
			webhook("comment_created", "To Do", "Done", "x", nil), tickets.IgnoredNotATransition,
		},
		"no status item": {
			[]byte(`{"webhookEvent":"jira:issue_updated","changelog":{"items":[{"field":"assignee"}]}}`),
			tickets.IgnoredNotATransition,
		},
		"not done":     {webhook("jira:issue_updated", "To Do", "In Progress", "x", nil), tickets.IgnoredNotDone},
		"done to done": {webhook("jira:issue_updated", "Done", "Done", "x", nil), tickets.IgnoredNotDone},
		"an other ticket": {
			webhook("jira:issue_updated", "To Do", "Done", "Fix the footer", nil), "",
		},
	}
	for name, c := range cases {
		got, err := hook.Receive(context.Background(), "t", c.body)
		if err != nil || got.Shipped || (c.want != "" && got.Ignored != c.want) {
			t.Errorf("%s gave %+v %v", name, got, err)
		}
	}
}

// @obligation AC-79
// TestALabelAndTheStatusCategoryMatchADoneTicket covers the label match and a status the category marks done.
func TestALabelAndTheStatusCategoryMatchADoneTicket(t *testing.T) {
	o, store, _ := outbox(t, &jira{})
	hook := tickets.Hook{Lessons: o.Lessons, Store: store, Connection: jiraConn}
	labelled := webhook("jira:issue_updated", "Review", "Finished", "plain", []string{"x", lessonID})
	got, err := hook.Receive(context.Background(), "t", labelled)
	if err != nil || !got.Shipped || got.Lesson != lessonID {
		t.Errorf("a labelled ticket in a done category gave %+v %v", got, err)
	}
}
