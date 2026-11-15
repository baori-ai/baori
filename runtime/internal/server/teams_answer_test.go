package server_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/channels"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

func TestAC36ATeamsCardPostsAndAnApproveInItResumesTheRun(t *testing.T) {
	s := newTeamsSite(t, shape{})
	runID, approval := s.waiting()
	if posted := teamsSent(s, "post"); len(posted) != 1 || !strings.Contains(posted[0], `"id":"`+teamsThread+`"`) ||
		!strings.Contains(posted[0], `"baori":"`+approval.ID+`:1"`) {
		t.Fatalf("got %v, want one card in the channel with its buttons", posted)
	}
	status, said := teamsPress(s, teamsButton(channels.PressApprove, saraTeams, approval))
	expectSaid(t, status, said, "Your answer was recorded.")
	expect(t, "status", s.engineStatus(runID), store.RunCompleted)
	answered := s.named(runID, events.NameApprovalAnswered)
	if len(answered) != 1 || answered[0]["by"] != saraName || answered[0]["via"] != teamsChannel {
		t.Errorf("AC-38: got %v, want answered by sara through teams", answered)
	}
	if !hasText(teamsSent(s, "update"), "Approved by sara through teams") {
		t.Errorf("got %v, want the card answered", teamsSent(s, "update"))
	}
}

func TestAC36AndAC39ARefusedTeamsPressRecordsNothingAndRepliesInItsInvokeOnly(t *testing.T) {
	cases := []struct {
		name, user, reason, reply string
	}{
		{"an unmapped user", nobodyTeams, unmappedReason, "You are not set up to answer approvals here"},
		{"a Slack id given as a Teams id", saraSlack, unmappedReason, "You are not set up"},
		{"an identity whose roles match no slot", kimTeams, "ineligible", "needs someone in another role"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := newTeamsSite(t, shape{})
			runID, approval := s.waiting()
			status, said := teamsPress(s, teamsButton(channels.PressApprove, c.user, approval))
			expectSaid(t, status, said, c.reply)
			if got := s.refusals(runID); len(got) != 1 || got[0] != c.reason || s.answers(approval.ID) != 0 {
				t.Fatalf("got %v and %d answers, want %s and none", got, s.answers(approval.ID), c.reason)
			}
			if len(teamsSent(s, "personal")) != 0 || hasText(teamsSent(s, "reply"), c.reply) {
				t.Error("got the refusal sent where others could read it")
			}
			teamsPress(s, teamsButton(channels.PressApprove, saraTeams, approval))
			expect(t, "AC-39: status", s.engineStatus(runID), store.RunCompleted)
		})
	}
}

func TestAC36TheRunsOwnStarterIsRefusedInTeamsAsInSlack(t *testing.T) {
	s := newTeamsSite(t, shape{})
	p, err := plan.Decode(strings.NewReader(string(s.files[refundFile].Data)))
	if err != nil {
		t.Fatal(err)
	}
	var input any
	_ = json.Unmarshal([]byte(ticketInput()), &input)
	runID, err := s.engine.Start(engine.StartRequest{Plan: p, Input: input, Actor: events.Actor{
		Kind: events.ActorKey, Name: saraName,
	}})
	if err != nil {
		t.Fatal(err)
	}
	s.settle()
	approval, _ := s.store.Approval(s.pendingID())
	status, said := teamsPress(s, teamsButton(channels.PressApprove, saraTeams, approval))
	expectSaid(t, status, said, "You started this run")
	if got := s.refusals(runID); len(got) != 1 || got[0] != "starter" || s.answers(approval.ID) != 0 {
		t.Fatalf("got %v, want refused as the starter", got)
	}
}

func TestAC36OneIdentityInSlackAndTeamsCountsOnce(t *testing.T) {
	s := newTeamsSite(t, shape{approvers: []string{leadRole, financeRole}})
	runID, approval := s.waiting()
	s.pressAs(button(channels.PressApprove, saraSlack, approval))
	status, said := teamsPress(s, teamsButton(channels.PressApprove, saraTeams, approval))
	expectSaid(t, status, said, "already has its answer")
	if s.answers(approval.ID) != 1 || s.engineStatus(runID) == store.RunCompleted {
		t.Fatal("got sara counted twice, want once")
	}
	if !hasText(teamsSent(s, "update"), "1 of 2 approved, by sara") {
		t.Errorf("got %v, want the progress on the Teams card", teamsSent(s, "update"))
	}
	teamsPress(s, teamsButton(channels.PressApprove, mayaTeams, approval))
	expect(t, "status", s.engineStatus(runID), store.RunCompleted)
}

func TestAC36AndAC37ATeamsAnswerAtTheDeadlineOnTheFakeClockIsLate(t *testing.T) {
	s := newTeamsSite(t, shape{})
	runID, approval := s.waiting()
	s.moveTo(approval.ExpiresAt)
	status, said := teamsPress(s, teamsButton(channels.PressApprove, saraTeams, approval))
	expectSaid(t, status, said, "The time to answer this approval ran out")
	expect(t, "status", s.engineStatus(runID), store.RunStopped)
	if got := s.refusals(runID); len(got) != 1 || got[0] != "late" {
		t.Errorf("got %v, want refused as late", got)
	}
}

func TestAC37AndAC39APressFromAnotherTenantIsRefusedAndTheCardStaysAnswerable(t *testing.T) {
	s := newTeamsSite(t, shape{})
	runID, approval := s.waiting()
	status, said := teamsFrom(s, teamsButton(channels.PressApprove, saraTeams, approval), otherTenant, s.clock.Now())
	expectSaid(t, status, said, "another organisation's Teams")
	refused := s.named(runID, events.NameApprovalAnswerRefused)
	if len(refused) != 1 || refused[0]["reason"] != "other-tenant" || refused[0]["channelUser"] != saraTeams ||
		s.answers(approval.ID) != 0 {
		t.Fatalf("AC-38: got %v, want the foreign press recorded with who pressed", refused)
	}
	status, said = teamsFrom(s, teamsButton(channels.PressChange, saraTeams, approval), otherTenant, s.clock.Now())
	expectSaid(t, status, said, "another organisation's Teams")
	teamsPress(s, teamsButton(channels.PressApprove, saraTeams, approval))
	expect(t, "status", s.engineStatus(runID), store.RunCompleted)
}

const otherTenant = "99999999-2222-3333-4444-555555555555"
