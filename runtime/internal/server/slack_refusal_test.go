package server_test

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/channels"
	"github.com/baori-ai/baori/runtime/internal/channels/slack"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

func TestARefusedPressRecordsNothingAndRepliesOnlyToThePresser(t *testing.T) {
	cases := []struct {
		name, user, reason, reply string
	}{
		{"AC-4: an unmapped user", nobodySlack, unmappedReason, "You are not set up to answer approvals here"},
		{"AC-41: a user whose name matches but whose id does not", saraName, unmappedReason, "You are not set up"},
		{"AC-5: an identity whose roles match no slot", kimSlack, "ineligible", "needs someone in another role"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := newSlackSite(t, shape{})
			runID, approval := s.waiting()
			if status, _ := s.pressAs(button(channels.PressApprove, c.user, approval)); status != http.StatusOK {
				t.Fatalf("got %d, want 200", status)
			}
			if got := s.refusals(runID); len(got) != 1 || got[0] != c.reason || s.answers(approval.ID) != 0 {
				t.Fatalf("got %v and %d answers, want %s and none", got, s.answers(approval.ID), c.reason)
			}
			replies := s.fake.Sent()
			last := replies[len(replies)-1]
			if last.Method != "chat.postEphemeral" || last.User != c.user || !strings.Contains(string(last.Body), c.reply) {
				t.Errorf("AC-40: got %+v, want a reply only %s sees", last, c.user)
			}
			s.pressAs(button(channels.PressApprove, saraSlack, approval))
			expect(t, "AC-24: status", s.engineStatus(runID), store.RunCompleted)
		})
	}
}

func TestAC6TheRunsOwnStarterIsRefusedInTheStyleOfIneligible(t *testing.T) {
	s := newSlackSite(t, shape{})
	p, err := plan.Decode(strings.NewReader(string(s.files[refundFile].Data)))
	if err != nil {
		t.Fatal(err)
	}
	var input any
	_ = json.Unmarshal([]byte(ticketInput()), &input)
	runID, err := s.engine.Start(engine.StartRequest{Plan: p, Input: input, Actor: events.Actor{
		Kind: events.ActorKey,
		Name: saraName,
	}})
	if err != nil {
		t.Fatal(err)
	}
	s.settle()
	approval, _ := s.store.Approval(s.pendingID())
	s.pressAs(button(channels.PressApprove, saraSlack, approval))
	if got := s.refusals(runID); len(got) != 1 || got[0] != "starter" || s.answers(approval.ID) != 0 {
		t.Fatalf("got %v, want refused as the starter", got)
	}
	if !hasText(s.sent("chat.postEphemeral"), "Your answer was not recorded.") {
		t.Errorf("AC-25: got %v, want the same style as an ineligible reply", s.sent("chat.postEphemeral"))
	}
	s.pressAs(button(channels.PressApprove, kimSlack, approval))
	s.writeApprovers(strings.Replace(approversFile, `"roles":["finance"]`, `"roles":["support-lead"]`, 1))
	s.pressAs(button(channels.PressApprove, mayaSlack, approval))
	expect(t, "AC-25: status", s.engineStatus(runID), store.RunCompleted)
}

func TestAC23AMappingRemovedAfterTheCardPostedIsUnmapped(t *testing.T) {
	s := newSlackSite(t, shape{})
	runID, approval := s.waiting()
	s.writeApprovers(`{"format":1,"people":{}}`)
	s.pressAs(button(channels.PressApprove, saraSlack, approval))
	if got := s.refusals(runID); len(got) != 1 || got[0] != unmappedReason || s.answers(approval.ID) != 0 {
		t.Errorf("got %v, want unmapped", got)
	}
}

func TestAC15APressThatDoesNotVerifyReachesNothing(t *testing.T) {
	s := newSlackSite(t, shape{})
	runID, approval := s.waiting()
	body := slack.Body(button(channels.PressApprove, saraSlack, approval))
	stale := slack.Sign(signingSentinel, s.clock.Now().Add(-10*time.Minute), body)
	unsigned := slack.Sign(signingSentinel, s.clock.Now(), body)
	unsigned.Del("X-Slack-Signature")
	cases := map[string]http.Header{
		"a wrong secret": slack.Sign("guess", s.clock.Now(), body), "a stale timestamp": stale, "no signature": unsigned,
	}
	sentBefore := len(s.fake.Sent())
	for name, header := range cases {
		if status, _ := s.post(header, body); status != http.StatusUnauthorized {
			t.Errorf("%s: got %d, want 401", name, status)
		}
	}
	if len(s.fake.Sent()) != sentBefore || s.answers(approval.ID) != 0 || len(s.refusals(runID)) != 0 {
		t.Error("got a reply, an answer or an event, want nothing")
	}
}

func TestAC16APressAtTheDeadlineIsLateAndOneTickBeforeCounts(t *testing.T) {
	for _, c := range []struct {
		name    string
		before  time.Duration
		outcome string
	}{{"AC-9: at the deadline", 0, store.RunStopped}, {"one tick before", time.Second, store.RunCompleted}} {
		t.Run(c.name, func(t *testing.T) {
			s := newSlackSite(t, shape{})
			runID, approval := s.waiting()
			s.moveTo(approval.ExpiresAt.Add(-c.before))
			s.pressAs(button(channels.PressApprove, saraSlack, approval))
			expect(t, "status", s.engineStatus(runID), c.outcome)
			if c.outcome == store.RunStopped && (!hasText(s.sent("chat.update"), "The time to answer ran out") ||
				s.refusals(runID)[0] != "late") {
				t.Errorf("AC-27: got %v %v, want refused as late and the card expired", s.refusals(runID), s.sent("chat.update"))
			}
		})
	}
}

func TestAC17TheConsoleMeetsTheSameDeadline(t *testing.T) {
	for _, c := range []struct {
		before time.Duration
		status int
	}{{0, http.StatusConflict}, {time.Second, http.StatusOK}} {
		t.Run("console answer "+c.before.String()+" before the deadline", func(t *testing.T) {
			s := newSlackSite(t, shape{})
			_, approval := s.waiting()
			s.moveTo(approval.ExpiresAt.Add(-c.before))
			s.expectStatus(http.MethodPost, "/api/approvals/"+approval.ID,
				`{"decision":"approved","by":"sara","revision":1}`, c.status)
		})
	}
}

func TestAC19AChangeOutsideWhatMayChangeIsRefusedServerSide(t *testing.T) {
	for _, change := range []map[string]string{
		{"email": "x@y"},
		{amountKey: "abc"},
		{amountKey: "99999"},
		{amountKey: "NaN"},
	} {
		s := newSlackSite(t, shape{})
		runID, approval := s.waiting()
		submit := channels.Press{
			Kind: channels.PressSubmit, User: saraSlack, Approval: approval.ID,
			Revision: approval.Revision, Change: change,
		}
		status, body := s.pressAs(submit)
		if status != http.StatusOK || !strings.Contains(body, `"response_action":"errors"`) {
			t.Errorf("%v: got %d %s, want the field errors", change, status, body)
		}
		if got := s.refusals(runID); len(got) != 1 || got[0] != "change-refused" || len(s.sent("chat.update")) != 0 {
			t.Errorf("%v: got %v, want an event and the card unchanged", change, got)
		}
	}
}

func TestAC21AHighRiskCardHasNoButtonsAndAForgedAnswerIsRefused(t *testing.T) {
	s := newSlackSite(t, shape{risk: "high"})
	runID, approval := s.waiting()
	if posted := s.sent("chat.postMessage"); len(posted) != 1 || strings.Contains(posted[0], `"type":"actions"`) {
		t.Fatalf("got %v, want a card with no buttons", posted)
	}
	s.pressAs(button(channels.PressApprove, saraSlack, approval))
	s.pressAs(channels.Press{
		Kind: channels.PressSubmit, User: saraSlack, Approval: approval.ID, Revision: 1,
		Change: map[string]string{amountKey: "10"},
	})
	if got := s.refusals(runID); len(got) != 2 || got[0] != "high-risk" || got[1] != "high-risk" ||
		s.answers(approval.ID) != 0 {
		t.Fatalf("AC-22: got %v, want both forged answers refused by the engine", got)
	}
	s.expectStatus(http.MethodPost, "/api/approvals/"+approval.ID, `{"decision":"approved","by":"sara","revision":1}`,
		http.StatusOK)
	s.settle()
	if !hasText(s.sent("chat.update"), "Approved by sara through console") {
		t.Errorf("AC-28: got %v, want the card answered from the console", s.sent("chat.update"))
	}
}

func TestAC28AnUnansweredHighRiskCardExpires(t *testing.T) {
	s := newSlackSite(t, shape{risk: "high"})
	_, approval := s.waiting()
	s.moveTo(approval.ExpiresAt)
	if err := s.engine.ExpireDue(); err != nil {
		t.Fatal(err)
	}
	s.settle()
	if !hasText(s.sent("chat.update"), "The time to answer ran out") {
		t.Errorf("got %v, want the card expired", s.sent("chat.update"))
	}
}

func TestAC39AConsoleAnswerStaysAnUnverifiedName(t *testing.T) {
	s := newSlackSite(t, shape{})
	runID, approval := s.waiting()
	s.expectStatus(http.MethodPost, "/api/approvals/"+approval.ID, `{"decision":"approved","by":"kim","revision":1}`,
		http.StatusOK)
	s.settle()
	answered, _ := s.store.Approval(approval.ID)
	if !answered.Answers[0].Unverified || answered.Answers[0].By != "kim" || len(s.refusals(runID)) != 0 {
		t.Errorf("got %+v, want kim recorded unverified with no check", answered.Answers)
	}
}

func TestAC40AFloodOfRefusedPressesIsRecordedAndOnlyThreeAnswered(t *testing.T) {
	s := newSlackSite(t, shape{})
	runID, approval := s.waiting()
	for range 5 {
		s.pressAs(button(channels.PressApprove, nobodySlack, approval))
	}
	if got := len(s.refusals(runID)); got != 5 {
		t.Errorf("got %d events, want 5", got)
	}
	if got := len(s.sent("chat.postEphemeral")); got != 3 {
		t.Errorf("got %d replies, want 3", got)
	}
	if hasText(s.sent("chat.postMessage"), "not set up") {
		t.Error("got a refusal in the thread, want it ephemeral only")
	}
}

func TestAC12NoTokenOrSecretInEventsCardsOrLogs(t *testing.T) {
	s := newSlackSite(t, shape{})
	runID, approval := s.waiting()
	s.pressAs(button(channels.PressApprove, nobodySlack, approval))
	s.pressAs(button(channels.PressChange, saraSlack, approval))
	s.pressAs(channels.Press{
		Kind: channels.PressSubmit, User: saraSlack, Approval: approval.ID, Revision: 1,
		Change: map[string]string{amountKey: "120"},
	})
	all, _ := s.store.Events(runID, 0)
	stream, _ := json.Marshal(all)
	cards, _ := s.store.Cards(approval.ID)
	kept, _ := json.Marshal(cards)
	sent := ""
	for _, call := range s.fake.Sent() {
		sent += string(call.Body) + call.Ref
	}
	for name, text := range map[string]string{
		"events": string(stream), "cards": string(kept), slackChannel: sent,
		"logs": s.logs.String(),
	} {
		for _, secret := range []string{signingSentinel, botSentinel, "response_url"} {
			if strings.Contains(text, secret) {
				t.Errorf("got %s in the %s, want it nowhere", secret, name)
			}
		}
	}
	if len(stream) < 1000 || !strings.Contains(sent, strconv.Itoa(120)) {
		t.Errorf("got a thin loop, want the full one checked")
	}
}
