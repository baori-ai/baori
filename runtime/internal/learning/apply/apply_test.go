package apply_test

import (
	"context"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/hooks"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/apply"
	"github.com/baori-ai/baori/runtime/internal/learning/rewrite"
)

func tenProposals(t *testing.T, w *world) (ids []string, rewrite rewrite.Proposal) {
	t.Helper()
	texts := []string{}
	for n := 1; n <= 10; n++ {
		state := learning.StateApproved
		if n > 8 {
			state = learning.StateRefused
		}
		w.propose(t, knowledge(n, state))
		ids = append(ids, lessonID(n))
		if n <= 8 {
			texts = append(texts, textOf(n))
		}
	}
	rewrite.Set = set
	rewrite.Documents = append(rewrite.Documents,
		docOf("refunds", strings.Join(texts[:4], " "), ids[:4]), docOf("returns", strings.Join(texts[4:], " "), ids[4:8]))
	return ids, rewrite
}

func docOf(id, text string, lessons []string) rewrite.Doc {
	return rewrite.Doc{ID: id, Text: text, Lessons: lessons}
}

// expect fails the test with the message when ok is false.
func expect(t *testing.T, ok bool, format string, args ...any) {
	t.Helper()
	if !ok {
		t.Errorf(format, args...)
	}
}

func (w *world) refusedRecord(t *testing.T, n int) bool {
	t.Helper()
	held, err := w.lessons.Refused(context.Background(), tenant, "fp-"+lessonID(n))
	if err != nil {
		t.Fatal(err)
	}
	return held
}

func (w *world) expectLesson(t *testing.T, n int) {
	t.Helper()
	approved := n <= 8
	expect(t, w.live(t, textOf(n)) == approved, "lesson %d live is %v, want %v", n, !approved, approved)
	if approved {
		expect(t, w.state(t, lessonID(n)) == learning.StateApplied, "lesson %d is not applied", n)
		return
	}
	expect(t, w.state(t, lessonID(n)) == learning.StateRefused, "lesson %d is not refused", n)
	expect(t, w.refusedRecord(t, n), "refused lesson %d has no refused record", n)
}

func expectRewritten(t *testing.T, result apply.Result, placed int) {
	t.Helper()
	if len(result.Sets) != 1 || len(result.Failed) != 0 {
		t.Fatalf("the result is %+v", result)
	}
	expect(t, result.Sets[0].Rewritten && len(result.Sets[0].Placed) == placed, "the set summary is %+v", result.Sets[0])
}

// @obligation AC-68
// TestEightOfTenApprovedGoLiveAfterTheChecks answers 10 proposals, 8 approved and 2 refused. The 2 never go live and
// keep refused records; the 8 go in together, live only once the proof ran on the rewritten result, each applied
// once and reported where it went.
func TestEightOfTenApprovedGoLiveAfterTheChecks(t *testing.T) {
	w := newWorld(t)
	ids, proposal := tenProposals(t, w)
	for n := 1; n <= 10; n++ {
		w.proofs.texts = append(w.proofs.texts, textOf(n))
	}
	result := w.apply(t, apply.Request{Lessons: ids, Rewrites: []rewrite.Proposal{proposal}})
	expect(t, w.proofs.ran == 8, "the proof ran %d times, want 8", w.proofs.ran)
	expect(t, !w.proofs.liveEarly, "a lesson was live before its proof ran on the result")
	expectRewritten(t, result, 8)
	for n := 1; n <= 10; n++ {
		w.expectLesson(t, n)
	}
	expect(t, len(w.events.named(events.NameLessonApplied)) == 8, "lesson.applied did not come 8 times")
	again := w.apply(t, apply.Request{Lessons: ids, Rewrites: []rewrite.Proposal{proposal}})
	expect(t, len(again.Skipped) == 8 && len(again.Refused) == 2, "a second answer gave %+v", again)
	expect(t, len(w.events.named(events.NameLessonApplied)) == 8, "a second answer applied again")
}

func (w *world) plainVersions(n int) []hooks.Version {
	return w.layer.Versions(hooks.EntryRef{
		Tenant: tenant, Family: hooks.FamilyKnowledge, Set: set, Entry: rewrite.PlainPrefix + lessonID(n),
	})
}

func expectFailedOnce(t *testing.T, result apply.Result) {
	t.Helper()
	if len(result.Failed) != 1 || result.Failed[0].Lesson != lessonID(1) || len(result.Sets[0].Placed) != 0 {
		t.Fatalf("the result is %+v", result)
	}
	expect(t, strings.Contains(result.Sets[0].Text(), "waits to be tried again"), "the summary offers no retry")
}

// @obligation AC-69
// TestAFailedWriteLeavesTheEntryWaiting fails the write of an approved knowledge lesson: its entry stays waiting and
// unreadable, the result shows the failure to retry, the lesson is never reported applied, and the retry applies it.
func TestAFailedWriteLeavesTheEntryWaiting(t *testing.T) {
	w := newWorld(t)
	w.propose(t, knowledge(1, learning.StateApproved))
	w.layer.FailApprove[rewrite.PlainPrefix+lessonID(1)] = true
	expectFailedOnce(t, w.apply(t, apply.Request{Lessons: []string{lessonID(1)}}))
	versions := w.plainVersions(1)
	expect(t, len(versions) == 1 && versions[0].Provenance.State == hooks.StateWaiting, "the entry is %+v", versions)
	expect(t, !w.live(t, textOf(1)), "an entry whose write failed is readable")
	expect(t, w.state(t, lessonID(1)) == learning.StateApproved, "a failed lesson left approved")
	expect(t, len(w.events.named(events.NameLessonApplied)) == 0, "a failed lesson was reported applied")
	delete(w.layer.FailApprove, rewrite.PlainPrefix+lessonID(1))
	retried := w.apply(t, apply.Request{Lessons: []string{lessonID(1)}})
	expect(t, len(retried.Failed) == 0 && w.live(t, textOf(1)), "the retry gave %+v", retried)
	expect(t, w.state(t, lessonID(1)) == learning.StateApplied, "the retried lesson is not applied")
}

func agentLesson(n int, kind learning.Kind, target string) learning.Lesson {
	l := knowledge(n, learning.StateApproved)
	l.Kind, l.Path, l.Target = kind, learning.PathTicket, target
	l.Text = "Ask for the order number before the refund.\nThe second line stays out of the title."
	return l
}

func (w *world) ticketOf(t *testing.T, n int) (learning.Ticket, bool) {
	t.Helper()
	ticket, found, err := w.tickets.Find(context.Background(), lessonID(n))
	if err != nil {
		t.Fatal(err)
	}
	return ticket, found
}

func (w *world) expectWidenRefused(t *testing.T, result apply.Result) {
	t.Helper()
	if len(result.Refused) != 1 || result.Refused[0].Reason != apply.ReasonWidens {
		t.Fatalf("the widening lesson gave %+v", result.Refused)
	}
	expect(t, w.refusedRecord(t, 1), "the widening lesson has no refused record")
	_, found := w.ticketOf(t, 1)
	expect(t, !found, "the widening lesson left as a ticket")
}

func (w *world) expectOneTicket(t *testing.T, result apply.Result) {
	t.Helper()
	ticket, found := w.ticketOf(t, 2)
	if !found || len(result.Tickets) != 1 || result.Tickets[0].Key != ticket.Key {
		t.Fatalf("the agent lesson left as %+v, found %v", result.Tickets, found)
	}
	brief := w.tickets.Briefs()[0]
	expect(t, len(brief.Cases) == 1, "the brief carries %d cases, want 1", len(brief.Cases))
	expect(t, brief.Title == "Ask for the order number before the refund.", "the brief title is %q", brief.Title)
	expect(t, len(w.events.named(events.NameLessonTicketed)) == 1, "lesson.ticketed did not come once")
}

// @obligation AC-74
// TestAgentChangesLeaveOnlyAsTickets applies an agent change lesson that would widen a permission against the live
// agent, and one that would not. The first is refused at apply with a refused record and no ticket; the second
// leaves only as its one ticket with its cases attached. Neither writes anything through the hooks layer.
func TestAgentChangesLeaveOnlyAsTickets(t *testing.T) {
	w := newWorld(t)
	w.propose(t, agentLesson(1, learning.KindSetup, "permission:payments:write"))
	w.propose(t, agentLesson(2, learning.KindPrompt, "prompt"))
	exposing := learning.Case{Agent: agent, Run: "run_" + lessonID(2), Sort: learning.SortExposing}
	if err := w.cases.Keep(context.Background(), tenant, exposing); err != nil {
		t.Fatal(err)
	}
	result := w.apply(t, apply.Request{Lessons: []string{lessonID(1), lessonID(2)}})
	w.expectWidenRefused(t, result)
	w.expectOneTicket(t, result)
	entries, _ := w.layer.Entries(context.Background(), tenant, set)
	expect(t, len(entries) == 0 && len(result.Sets) == 0, "an agent change wrote %+v", entries)
	again := w.apply(t, apply.Request{Lessons: []string{lessonID(2)}})
	expect(t, len(again.Tickets) == 0 && len(w.tickets.Briefs()) == 1, "a second apply sent another ticket: %+v", again)
}
