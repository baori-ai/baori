package phasehwire_test

import (
	"context"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/learntable"
)

// @obligation AC-52
// TestTheOneInboxCarriesProposalsOnceWired proposes a knowledge lesson and an agent change lesson from Momo's run,
// finds both waiting in the one approval inbox beside every other approval, approves both there and resumes the
// run: the knowledge lesson is filed as a live entry and the agent change leaves as its one ticket, on the console
// when no ticket connection is set, kept so a second apply makes no second ticket.
func TestTheOneInboxCarriesProposalsOnceWired(t *testing.T) {
	g := wiredGuard(t, withApprovers(t))
	g.startMomo(t)
	knowledge := g.propose(t, "knowledge", "data", orderID, policies)
	change := g.propose(t, "prompt", "ticket", "Ask for the order id before the refund step.", refund)
	g.checkOneInbox(t)
	applied := g.answered(t, knowledge, change)
	for _, id := range []string{knowledge, change} {
		if l := g.lesson(t, id); l.State != learning.StateApplied {
			t.Fatalf("lesson %s is %s: %s", id, l.State, jsonOf(t, applied.output))
		}
	}
	if placed := g.customs(t, momoRun, "lesson.applied"); len(placed) != 1 || placed[0][keyLesson] != knowledge {
		t.Fatalf("lesson.applied was %v", placed)
	}
	ticket, has, err := g.ticketOf(change)
	if err != nil || !has || ticket.State != learning.TicketPending || ticket.Connection != consoleTickets {
		t.Fatalf("the agent change left %+v %v (%v)", ticket, has, err)
	}
	g.apply(change)
	if after, _, _ := g.ticketOf(change); after.Attempts != ticket.Attempts {
		t.Fatalf("a second apply sent the ticket again: %+v", after)
	}
}

// checkOneInbox opens an ordinary approval beside the two proposals and finds all three waiting in the one inbox.
func (g *guard) checkOneInbox(t *testing.T) {
	t.Helper()
	if err := g.store.CreateApproval(store.Approval{
		ID: "apr_refund", RunID: runOne, Path: "approve", Approvers: []string{"owner"}, Count: 1,
		Status: store.ApprovalPending,
	}); err != nil {
		t.Fatal(err)
	}
	if pending, err := g.w.Store.PendingApprovals(); err != nil || len(pending) != 3 {
		t.Fatalf("the inbox holds %d approvals (%v)", len(pending), err)
	}
}

func (g *guard) ticketOf(lesson string) (learning.Ticket, bool, error) {
	return learntable.Tickets{D: g.cases().D}.Get(context.Background(), tenant, lesson)
}
