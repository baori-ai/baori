package tickets_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/learningtest"
	"github.com/baori-ai/baori/runtime/internal/learning/tickets"
)

// @obligation AC-77
// TestOneTicketPerLesson sends a lesson to a Jira that fails once then works, and to one that already holds an issue
// with the lesson id, and finds one ticket each, with the cases attached, found by a search before any create.
func TestOneTicketPerLesson(t *testing.T) {
	flaky := &jira{failCreates: 1}
	o, store, said := outbox(t, flaky)
	checkFailingCreate(t, &o)
	checkRetryCreates(t, &o)
	third, _ := o.Send(context.Background(), "t", lessonID)
	if third.Ticket.Key != firstKey || flaky.creates != 2 || len(flaky.issues) != 1 {
		t.Errorf("a third send made another: %d creates, %d issues", flaky.creates, len(flaky.issues))
	}
	checkMadeTicket(t, flaky.issues[0], store, *said)
	held := &jira{issues: []issue{{key: "PROJ-3", summary: "[" + lessonID + "] earlier"}}}
	again, _, _ := outbox(t, held)
	got, err := again.Send(context.Background(), "t", lessonID)
	if err != nil || got.Ticket.Key != "PROJ-3" || held.creates != 0 {
		t.Errorf("an issue already there gave %+v %v with %d creates", got, err, held.creates)
	}
}

// checkFailingCreate finds the first send, with a create that fails, left pending on the console with the reason.
func checkFailingCreate(t *testing.T, o *tickets.Outbox) {
	t.Helper()
	first, err := o.Send(context.Background(), "t", lessonID)
	if err != nil || !first.Console || first.Ticket.State != learning.TicketPending || first.Ticket.Attempts != 1 ||
		!strings.Contains(first.Reason, "jira is unavailable") {
		t.Fatalf("a failing create gave %+v %v", first, err)
	}
}

// checkRetryCreates finds the retry made as a ticket with the next key and its address.
func checkRetryCreates(t *testing.T, o *tickets.Outbox) {
	t.Helper()
	second, err := o.Send(context.Background(), "t", lessonID)
	if err != nil || second.Console || second.Ticket.State != learning.TicketCreated || second.Ticket.Key != firstKey ||
		second.Ticket.Attempts != 2 || second.Ticket.URL != firstURL {
		t.Fatalf("the retry gave %+v %v", second, err)
	}
}

// checkMadeTicket finds the one issue carrying the lesson id and both runs, the ticket kept created and nothing said.
func checkMadeTicket(t *testing.T, made issue, store *fakeStore, said []string) {
	t.Helper()
	if !strings.Contains(made.summary, lessonID) || !strings.Contains(made.description, "run_exposing") ||
		!strings.Contains(made.description, "run_kept") || store.rows[lessonID].State != learning.TicketCreated ||
		len(said) != 0 {
		t.Errorf("the ticket is %+v, kept %+v, said %v", made, store.rows[lessonID], said)
	}
}

// @obligation AC-77
// TestARetryAfterALostSaveFindsTheTicketItMade covers the create that worked while the run database failed.
func TestARetryAfterALostSaveFindsTheTicketItMade(t *testing.T) {
	j := &jira{}
	o, store, _ := outbox(t, j)
	store.failing = 1
	if _, err := o.Send(context.Background(), "t", lessonID); err == nil {
		t.Fatal("a lost save was not reported")
	}
	got, err := o.Send(context.Background(), "t", lessonID)
	if err != nil || got.Ticket.Key != firstKey || j.creates != 1 || len(j.issues) != 1 {
		t.Errorf("the retry gave %+v %v, %d creates", got, err, j.creates)
	}
}

// @obligation AC-77
// TestTheSenderPassesTheSharedTicketRules runs the rules every ticket sender keeps over the Jira sender.
func TestTheSenderPassesTheSharedTicketRules(t *testing.T) {
	learningtest.Run(t, learningtest.Harness{Tickets: func(*testing.T) learning.TicketSender {
		told := []map[string]any{}
		return sender(&jira{}, &told)
	}})
}

// @obligation AC-78
// TestNoTicketSystemFallsBackToTheConsole sends with no connection, with a search that fails and with a create that
// keeps failing, and finds the ticket pending each time, then made when a system answers.
func TestNoTicketSystemFallsBackToTheConsole(t *testing.T) {
	j := &jira{failSearch: true, failCreates: 4}
	o, store, _ := outbox(t, j)
	sender := o.Sender
	o.Sender = nil
	checkNoConnection(t, &o, store)
	o.Sender = sender
	blind, _ := o.Send(context.Background(), "t", lessonID)
	if !blind.Console || j.creates != 0 || blind.Ticket.Attempts != 2 {
		t.Errorf("a failed search still created: %+v, %d creates", blind, j.creates)
	}
	j.failSearch = false
	checkFailingCreatesStayPending(t, &o, store)
	done, _ := o.Send(context.Background(), "t", lessonID)
	if done.Console || done.Ticket.State != learning.TicketCreated {
		t.Errorf("the system answering gave %+v", done)
	}
}

// checkNoConnection finds the first send with no sender left pending on the console, with the reason it gave.
func checkNoConnection(t *testing.T, o *tickets.Outbox, store *fakeStore) {
	t.Helper()
	first, err := o.Send(context.Background(), "t", lessonID)
	if err != nil || !first.Console || first.Reason != tickets.NoConnection || first.Ticket.Connection != "console" ||
		store.rows[lessonID].State != learning.TicketPending {
		t.Fatalf("no connection gave %+v %v", first, err)
	}
}

// checkFailingCreatesStayPending finds four failing creates each left on the console, and the ticket pending after six
// tries in all.
func checkFailingCreatesStayPending(t *testing.T, o *tickets.Outbox, store *fakeStore) {
	t.Helper()
	for range 4 {
		if sent, _ := o.Send(context.Background(), "t", lessonID); !sent.Console {
			t.Fatalf("a failing create left the console: %+v", sent)
		}
	}
	if store.rows[lessonID].State != learning.TicketPending || store.rows[lessonID].Attempts != 6 {
		t.Errorf("the ticket is %+v, want pending after 6 tries", store.rows[lessonID])
	}
}

// @obligation AC-78
// TestOnlyAnApprovedAgentChangeMakesATicket refuses a lesson that is missing, data, or not approved.
func TestOnlyAnApprovedAgentChangeMakesATicket(t *testing.T) {
	o, _, _ := outbox(t, &jira{})
	ctx := context.Background()
	if _, err := o.Send(ctx, "t", "L-nobody"); !errors.Is(err, tickets.ErrNotApproved) {
		t.Errorf("a missing lesson gave %v", err)
	}
	for name, change := range map[string]func(*learning.Lesson){
		"data":     func(l *learning.Lesson) { l.Path = learning.PathData; l.Fingerprint = "f-d" },
		"proposed": func(l *learning.Lesson) { l.State = learning.StateProposed; l.Fingerprint = "f-p" },
	} {
		l, _, _ := o.Lessons.Lesson(ctx, "t", lessonID)
		l.ID = "L-" + name
		change(&l)
		if err := o.Lessons.Save(ctx, "t", l); err != nil {
			t.Fatal(err)
		}
		if _, err := o.Send(ctx, "t", l.ID); !errors.Is(err, tickets.ErrNotApproved) {
			t.Errorf("%s gave %v", name, err)
		}
	}
}

// @obligation AC-79
// TestShippedIsMarkedOnce delivers the done transition twice and then a reopen, and finds the lesson shipped once.
func TestShippedIsMarkedOnce(t *testing.T) {
	j := &jira{}
	o, store, _ := outbox(t, j)
	if _, err := o.Send(context.Background(), "t", lessonID); err != nil {
		t.Fatal(err)
	}
	hook := tickets.Hook{Lessons: o.Lessons, Store: store, Connection: jiraConn, Now: epoch}
	checkDoneShipsOnce(t, hook)
	reopen := webhook("jira:issue_updated", "Done", "In Progress", "["+lessonID+"] refunds", nil)
	if got, _ := hook.Receive(context.Background(), "t", reopen); got.Shipped || got.Ignored != tickets.IgnoredNotDone {
		t.Errorf("the reopen gave %+v", got)
	}
	l, _, _ := o.Lessons.Lesson(context.Background(), "t", lessonID)
	if l.State != learning.StateShipped || store.rows[lessonID].State != learning.TicketShipped {
		t.Errorf("the lesson is %s and its ticket %s", l.State, store.rows[lessonID].State)
	}
}

// checkDoneShipsOnce finds the first done delivery shipping the lesson and the repeat of it ignored as already shipped.
func checkDoneShipsOnce(t *testing.T, hook tickets.Hook) {
	t.Helper()
	done := webhook("jira:issue_updated", "In Progress", "Done", "["+lessonID+"] refunds", nil)
	first, err := hook.Receive(context.Background(), "t", done)
	if err != nil || !first.Shipped || first.Lesson != lessonID {
		t.Fatalf("the first delivery gave %+v %v", first, err)
	}
	second, err := hook.Receive(context.Background(), "t", done)
	if err != nil || second.Shipped || second.Ignored != tickets.IgnoredAlready {
		t.Errorf("the repeat gave %+v %v", second, err)
	}
}
