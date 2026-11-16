package server_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/channels"
	"github.com/baori-ai/baori/runtime/internal/channels/teams"
	"github.com/baori-ai/baori/runtime/internal/store"
)

func teamsSubmit(approval store.Approval, change map[string]string) channels.Press {
	return channels.Press{
		Kind: channels.PressSubmit, User: saraTeams, Approval: approval.ID, Revision: approval.Revision, Change: change,
	}
}

func TestAC43TheTeamsChangeFormHoldsOnlyTheFieldsAPersonMayChangeAndApprovesThem(t *testing.T) {
	s := newTeamsSite(t, shape{})
	runID, approval := s.waiting()
	status, form := teamsPress(s, teamsButton(channels.PressChange, saraTeams, approval))
	if status != http.StatusOK || !strings.Contains(form, `"id":"amount"`) || strings.Count(form, `"Input.Text"`) != 1 ||
		!strings.Contains(form, `"value":"140"`) || s.answers(approval.ID) != 0 {
		t.Fatalf("got %d %s, want the dialog with the one field and no answer", status, form)
	}
	status, said := teamsPress(s, teamsSubmit(approval, map[string]string{amountKey: "120"}))
	expectSaid(t, status, said, `"task":{"type":"message","value":"Your answer was recorded.`)
	expect(t, "status", s.engineStatus(runID), store.RunCompleted)
	if !hasText(teamsSent(s, "update"), "**Amount**: proposed 140, approved 120") {
		t.Errorf("got %v, want proposed beside approved", teamsSent(s, "update"))
	}
}

func TestAC40AChangeFormClosedWithoutSubmitLeavesTheApprovalOpenUntilItsDeadline(t *testing.T) {
	s := newTeamsSite(t, shape{})
	runID, approval := s.waiting()
	teamsPress(s, teamsButton(channels.PressChange, saraTeams, approval))
	closed := teamsSubmit(approval, nil)
	if status, said := teamsPress(s, closed); status != http.StatusOK || said != "" {
		t.Fatalf("got %d %q, want an empty answer", status, said)
	}
	if s.answers(approval.ID) != 0 || len(s.refusals(runID)) != 0 || len(teamsSent(s, "update")) != 0 {
		t.Fatal("got an answer, a refusal or a card change, want the approval open")
	}
	s.moveTo(approval.ExpiresAt)
	if err := s.engine.ExpireDue(); err != nil {
		t.Fatal(err)
	}
	s.settle()
	expect(t, "status", s.engineStatus(runID), store.RunStopped)
	if !hasText(teamsSent(s, "update"), "The time to answer ran out") {
		t.Errorf("got %v, want the card expired at its deadline", teamsSent(s, "update"))
	}
}

func TestAC41AChangeWithAnExtraOrRenamedFieldIsRefusedInTheGuard(t *testing.T) {
	for _, change := range []map[string]string{
		{amountKey: "120", "contact": "x@y.example"},
		{"amountRenamed": "120"},
	} {
		s := newTeamsSite(t, shape{})
		runID, approval := s.waiting()
		status, said := teamsPress(s, teamsSubmit(approval, change))
		expectSaid(t, status, said, "This field cannot be changed here.")
		if got := s.refusals(runID); len(got) != 1 || got[0] != changeRefused || s.answers(approval.ID) != 0 {
			t.Errorf("%v: got %v, want refused and recorded", change, got)
		}
	}
}

func TestAC44AChangeSentAfterTheDeadlineIsRefusedForItsPresserAlone(t *testing.T) {
	s := newTeamsSite(t, shape{})
	runID, approval := s.waiting()
	teamsPress(s, teamsButton(channels.PressChange, saraTeams, approval))
	s.moveTo(approval.ExpiresAt)
	status, said := teamsPress(s, teamsSubmit(approval, map[string]string{amountKey: "120"}))
	expectSaid(t, status, said, "The time to answer ran out, so this change was not sent.")
	if s.answers(approval.ID) != 0 || len(teamsSent(s, "personal")) != 0 || len(teamsSent(s, "reply")) != 0 {
		t.Error("got an answer or a reply others could read, want neither")
	}
	if got := s.refusals(runID); len(got) != 1 || got[0] != changeRefused {
		t.Errorf("got %v, want the late change recorded", got)
	}
	_, again := teamsPress(s, teamsButton(channels.PressChange, saraTeams, approval))
	expectSaid(t, http.StatusOK, again, "The time to answer this approval ran out")
}

func TestAC42AnAnswerWhoseReplyAddressIsOutsideTheHostsIsRefusedWithNoCall(t *testing.T) {
	s := newTeamsSite(t, shape{})
	runID, approval := s.waiting()
	outside := "https://evil.example/teams/"
	before := len(teamsFake(s).Sent())
	header := teamsFake(s).Token(teamsApp, s.clock.Now(), outside)
	body := teams.Activity(teamsButton(channels.PressApprove, saraTeams, approval), teamsTenant, outside)
	if status, _ := s.postTo("/webhooks/teams/answers", header, body); status != http.StatusForbidden {
		t.Fatalf("got %d, want 403", status)
	}
	if len(teamsFake(s).Sent()) != before || s.answers(approval.ID) != 0 || len(s.refusals(runID)) != 0 ||
		!strings.Contains(s.logs.String(), "outside its connection's hosts") {
		t.Error("got a call, an answer or no record of the refusal")
	}
}

func TestAC37AndAC38AForgedExpiredOrMismatchedTokenReachesNothing(t *testing.T) {
	s := newTeamsSite(t, shape{})
	runID, approval := s.waiting()
	stranger := newTeamsSite(t, shape{})
	body := teams.Activity(teamsButton(channels.PressApprove, saraTeams, approval), teamsTenant, teams.FakeService)
	now := s.clock.Now()
	cases := map[string]http.Header{
		"a forged key":     teamsFake(stranger).Token(teamsApp, now, teams.FakeService),
		"an expired token": teamsFake(s).Token(teamsApp, now.Add(-2*time.Hour), teams.FakeService),
		"another bot":      teamsFake(s).Token("another-bot", now, teams.FakeService),
		"another address":  teamsFake(s).Token(teamsApp, now, "https://smba.trafficmanager.net/emea/"),
		"no token":         {"Content-Type": {"application/json"}},
	}
	for name, header := range cases {
		if status, _ := s.postTo("/webhooks/teams/answers", header, body); status != http.StatusUnauthorized {
			t.Errorf("%s: got %d, want 401", name, status)
		}
	}
	if s.answers(approval.ID) != 0 || len(s.refusals(runID)) != 0 ||
		strings.Count(s.logs.String(), "a webhook delivery was refused") != len(cases) {
		t.Error("got an answer or an event, or a refusal not logged with when")
	}
}

func TestAC38AReplayedTeamsAnswerChangesNothing(t *testing.T) {
	s := newTeamsSite(t, shape{})
	runID, approval := s.waiting()
	header := teamsFake(s).Token(teamsApp, s.clock.Now(), teams.FakeService)
	body := teams.Activity(teamsButton(channels.PressApprove, saraTeams, approval), teamsTenant, teams.FakeService)
	s.postTo("/webhooks/teams/answers", header, body)
	all, _ := s.store.Events(runID, 0)
	_, said := s.postTo("/webhooks/teams/answers", header, body)
	again, _ := s.store.Events(runID, 0)
	if len(again) != len(all) || s.answers(approval.ID) != 1 || !strings.Contains(said, "already has its answer") {
		t.Errorf("got %d events after %d and %q, want the replay to change nothing", len(again), len(all), said)
	}
}

func TestAC61NoTeamsTokenReachesAnEventACardOrALog(t *testing.T) {
	s := newTeamsSite(t, shape{})
	runID, approval := s.waiting()
	header := teamsFake(s).Token(teamsApp, s.clock.Now(), teams.FakeService)
	token := strings.TrimPrefix(header.Get("Authorization"), "Bearer ")
	teamsPress(s, teamsButton(channels.PressApprove, nobodyTeams, approval))
	teamsPress(s, teamsSubmit(approval, map[string]string{amountKey: "abc"}))
	teamsPress(s, teamsButton(channels.PressApprove, saraTeams, approval))
	all, _ := s.store.Events(runID, 0)
	stream, _ := json.Marshal(all)
	sent := ""
	for _, call := range teamsFake(s).Sent() {
		sent += string(call.Body) + call.Ref
	}
	for name, text := range map[string]string{"the run": string(stream), "teams": sent, "logs": s.logs.String()} {
		if token == "" || strings.Contains(text, token[:40]) || strings.Contains(text, "Bearer") {
			t.Errorf("got the token in the %s", name)
		}
	}
}
