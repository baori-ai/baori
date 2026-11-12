package server_test

import (
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/channels"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

func (s *slackSite) expectOneCard(approval store.Approval) {
	s.t.Helper()
	posted := s.sent("chat.postMessage")
	if len(posted) != 1 || !strings.Contains(posted[0], `"channel":"#refund-approvals"`) ||
		!strings.Contains(posted[0], `"value":"`+approval.ID+`:1"`) {
		s.t.Fatalf("got %v, want one card with its buttons", posted)
	}
}

func TestAC2ACardPostsAndASignedApproveResumesTheRun(t *testing.T) {
	s := newSlackSite(t, shape{})
	runID, approval := s.waiting()
	s.expectOneCard(approval)
	cards := s.named(runID, events.NameNotifySent)
	if cards[len(cards)-1]["card"] != postedCard || cards[len(cards)-1]["thread"] != "C0FAKE:1793714400.000001" {
		t.Errorf("got %v, want notify.sent of the posted card and its thread", cards)
	}
	if status, _ := s.pressAs(button(channels.PressApprove, saraSlack, approval)); status != http.StatusOK {
		t.Fatalf("got %d, want 200", status)
	}
	expect(t, "status", s.engineStatus(runID), store.RunCompleted)
	answered := s.named(runID, events.NameApprovalAnswered)
	if len(answered) != 1 || answered[0]["by"] != saraName || answered[0]["via"] != slackChannel {
		t.Errorf("AC-36: got %v, want answered by sara through slack", answered)
	}
	if !hasText(s.sent("chat.update"), "Approved by sara through slack") {
		t.Errorf("FR-11: got %v, want the card answered", s.sent("chat.update"))
	}
}

func TestAC3TheChangeModalApprovesADifferentAmount(t *testing.T) {
	s := newSlackSite(t, shape{})
	runID, approval := s.waiting()
	s.pressAs(button(channels.PressChange, saraSlack, approval))
	if modal := s.sent("views.open"); len(modal) != 1 || !strings.Contains(modal[0], `"initial_value":"140"`) {
		t.Fatalf("got %v, want the modal with the proposed amount", modal)
	}
	if s.answers(approval.ID) != 0 {
		t.Fatal("AC-14: got an answer from opening the modal, want none")
	}
	submit := channels.Press{
		Kind: channels.PressSubmit, User: saraSlack, Approval: approval.ID, Revision: approval.Revision,
		Change: map[string]string{amountKey: "120"},
	}
	if status, body := s.pressAs(submit); status != http.StatusOK || body != "" {
		t.Fatalf("got %d %q, want 200 that closes the modal", status, body)
	}
	expect(t, "status", s.engineStatus(runID), store.RunCompleted)
	if !hasText(s.sent("chat.update"), "*Amount*: proposed 140, approved 120") {
		t.Errorf("got %v, want proposed beside approved", s.sent("chat.update"))
	}
}

func TestAC32AModalClosedWithoutSubmitLeavesTheCardOpen(t *testing.T) {
	s := newSlackSite(t, shape{})
	runID, approval := s.waiting()
	s.pressAs(button(channels.PressChange, saraSlack, approval))
	closed := channels.Press{
		Kind: channels.PressClosed, User: saraSlack, Approval: approval.ID,
		Revision: approval.Revision,
	}
	if status, _ := s.pressAs(closed); status != http.StatusOK {
		t.Fatalf("got %d, want 200", status)
	}
	if s.answers(approval.ID) != 0 || len(s.sent("chat.update")) != 0 || len(s.refusals(runID)) != 0 {
		t.Fatal("got a change, want the card unanswered")
	}
	s.pressAs(button(channels.PressApprove, saraSlack, approval))
	expect(t, "status", s.engineStatus(runID), store.RunCompleted)
}

func TestAC8ASecondPressOfTheSameButtonChangesNothing(t *testing.T) {
	s := newSlackSite(t, shape{})
	runID, approval := s.waiting()
	press := button(channels.PressApprove, saraSlack, approval)
	s.pressAs(press)
	all, _ := s.store.Events(runID, 0)
	if status, _ := s.pressAs(press); status != http.StatusOK {
		t.Fatalf("AC-33: got %d, want 200", status)
	}
	again, _ := s.store.Events(runID, 0)
	if len(again) != len(all) || s.answers(approval.ID) != 1 {
		t.Errorf("AC-33: got %d events after %d, want no new answer, event or resume", len(again), len(all))
	}
	if !hasText(s.sent("chat.postEphemeral"), "already has its answer") {
		t.Errorf("AC-26: got %v, want an already-answered reply", s.sent("chat.postEphemeral"))
	}
}

func TestAC7OneIdentityInSlackAndTheConsoleCountsOnce(t *testing.T) {
	s := newSlackSite(t, shape{approvers: []string{"support-lead", "finance"}})
	runID, approval := s.waiting()
	s.pressAs(button(channels.PressApprove, saraSlack, approval))
	s.expectStatus(http.MethodPost, "/api/approvals/"+approval.ID,
		`{"decision":"approved","by":"sara","slot":"finance","revision":1}`, http.StatusConflict)
	if s.answers(approval.ID) != 1 || s.engineStatus(runID) == store.RunCompleted {
		t.Fatal("got sara counted twice, want once")
	}
	if !hasText(s.sent("chat.update"), "1 of 2 approved, by sara") {
		t.Errorf("FR-10: got %v, want the progress on the card", s.sent("chat.update"))
	}
	s.pressAs(button(channels.PressApprove, mayaSlack, approval))
	expect(t, "status", s.engineStatus(runID), store.RunCompleted)
}

func TestAC29AConsoleAnswerUpdatesTheCardAndASlackPressCountsOnce(t *testing.T) {
	s := newSlackSite(t, shape{})
	runID, approval := s.waiting()
	s.expectStatus(http.MethodPost, "/api/approvals/"+approval.ID, `{"decision":"approved","by":"sara","revision":1}`,
		http.StatusOK)
	s.settle()
	if !hasText(s.sent("chat.update"), "Approved by sara through console") {
		t.Fatalf("got %v, want the card answered from the console", s.sent("chat.update"))
	}
	s.pressAs(button(channels.PressApprove, saraSlack, approval))
	if s.answers(approval.ID) != 1 || len(s.refusals(runID)) != 0 {
		t.Errorf("got %d answers %v, want one and no refusal", s.answers(approval.ID), s.refusals(runID))
	}
}

func TestAC10AMaterialEditVoidsTheCardAndPostsANewOne(t *testing.T) {
	s := newSlackSite(t, shape{approvers: []string{"support-lead", "finance"}})
	runID, approval := s.waiting()
	s.pressAs(button(channels.PressApprove, saraSlack, approval))
	submit := channels.Press{
		Kind: channels.PressSubmit, User: mayaSlack, Approval: approval.ID, Revision: approval.Revision,
		Change: map[string]string{amountKey: "100"},
	}
	s.pressAs(submit)
	if posted := s.sent("chat.postMessage"); len(posted) != 2 || !strings.Contains(posted[1],
		`"value":"`+approval.ID+`:2"`) {
		t.Fatalf("got %v, want a new card at revision 2", posted)
	}
	if !hasText(s.sent("chat.update"), "Replaced: a value changed") || !hasText(s.sent("chat.update"),
		"p1793714400000002") {
		t.Errorf("got %v, want the old card voided with a link to the new one", s.sent("chat.update"))
	}
	s.pressAs(button(channels.PressApprove, saraSlack, approval))
	if got := s.refusals(runID); len(got) != 1 || got[0] != "replaced" {
		t.Errorf("AC-27: got %v, want a press on the voided card refused as replaced", got)
	}
	again, _ := s.store.Approval(approval.ID)
	s.pressAs(button(channels.PressApprove, saraSlack, again))
	expect(t, "status", s.engineStatus(runID), store.RunCompleted)
}

func TestAC18TwoAnswersAtOnceRecordExactlyOne(t *testing.T) {
	s := newSlackSite(t, shape{})
	_, approval := s.waiting()
	var both sync.WaitGroup
	both.Go(func() { s.pressAs(button(channels.PressApprove, saraSlack, approval)) })
	both.Go(func() {
		s.do(http.MethodPost, "/api/approvals/"+approval.ID, `{"decision":"approved","by":"olu","revision":1}`)
	})
	both.Wait()
	s.settle()
	if got := s.answers(approval.ID); got != 1 {
		t.Errorf("got %d answers, want exactly one", got)
	}
}

func TestAC36APressPlayedOnFakesGoesThroughTheSameEntry(t *testing.T) {
	s := newSlackSite(t, shape{fake: true})
	runID, approval := s.waiting()
	body := `{"approvalId":"` + approval.ID + `","revision":1,"user":"` + saraSlack + `","action":"approve"}`
	s.expectStatus(http.MethodPost, "/api/channels/slack/press", body, http.StatusOK)
	s.settle()
	expect(t, "status", s.engineStatus(runID), store.RunCompleted)
	answered := s.named(runID, events.NameApprovalAnswered)
	if len(answered) != 1 || answered[0]["via"] != slackChannel || answered[0]["by"] != saraName {
		t.Errorf("got %v, want the run's events to show sara answered from Slack", answered)
	}
	s.expectStatus(http.MethodPost, "/api/channels/teams/press", body, http.StatusNotFound)
}

func TestAC36APressOnFakesNeedsTheDevKeyOrOperator(t *testing.T) {
	s := newSlackSite(t, shape{fake: true, keyed: true})
	runID, approval := s.waiting()
	body := `{"approvalId":"` + approval.ID + `","revision":1,"user":"` + saraSlack + `","action":"approve"}`
	for _, key := range []string{s.keys.refundOnly, s.keys.desk} {
		if got := s.fetch(http.MethodPost, "/api/channels/slack/press", key, body); got.status != http.StatusForbidden {
			t.Fatalf("got %d %s, want a key without operator refused", got.status, got.body)
		}
	}
	s.settle()
	if s.answers(approval.ID) != 0 {
		t.Fatal("got an answer from a refused press, want none")
	}
	if got := s.fetch(http.MethodPost, "/api/channels/slack/press", s.keys.ops, body); got.status != http.StatusOK {
		t.Fatalf("got %d %s, want an operator key to press", got.status, got.body)
	}
	s.settle()
	expect(t, "status", s.engineStatus(runID), store.RunCompleted)
}
