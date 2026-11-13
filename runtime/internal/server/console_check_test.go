package server_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/channels"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

// startedBy starts the refund as a key holder of that name and waits for its approval.
func startedBy(s *slackSite, name string) (string, store.Approval) {
	s.t.Helper()
	p, err := plan.Decode(strings.NewReader(string(s.files[refundFile].Data)))
	if err != nil {
		s.t.Fatal(err)
	}
	var input any
	_ = json.Unmarshal([]byte(ticketInput()), &input)
	runID, err := s.engine.Start(engine.StartRequest{Plan: p, Input: input, Actor: events.Actor{
		Kind: events.ActorKey, Name: name,
	}})
	if err != nil {
		s.t.Fatal(err)
	}
	s.settle()
	approval, err := s.store.Approval(s.pendingID())
	if err != nil {
		s.t.Fatal(err)
	}
	return runID, approval
}

const leadRole = "support-lead"

func consoleAnswer(name, via string) string {
	return `{"decision":"approved","by":"` + name + `","revision":1,"via":"` + via + `"}`
}

// refusedOverTheAPI posts the answer as the console or the API would and expects the shared refusal.
func refusedOverTheAPI(t *testing.T, s *slackSite, id, name, via string, want error) {
	t.Helper()
	answer := s.expectStatus(http.MethodPost, approvePath+id, consoleAnswer(name, via), http.StatusForbidden)
	if got := field(t, answer, "error"); got != want.Error() {
		t.Errorf("%s by %s: got %q, want %q", via, name, got, want)
	}
}

func expectNothingSent(t *testing.T, s *slackSite, approvalID string) {
	t.Helper()
	expect(t, "answers recorded", s.answers(approvalID), 0)
	expect(t, "sends", len(s.stub.CallsTo(workertest.EndpointExecute, "refund")), 0)
}

func TestAC1AndAC3AConsoleAnswerMeetsTheSameRoleAndStarterCheckAsSlack(t *testing.T) {
	s := newSlackSite(t, shape{})
	runID, approval := startedBy(s, saraName)
	refusedOverTheAPI(t, s, approval.ID, "kim", "view", approvers.ErrIneligible)
	refusedOverTheAPI(t, s, approval.ID, "local developer", "view", approvers.ErrIneligible)
	refusedOverTheAPI(t, s, approval.ID, saraName, "view", approvers.ErrStarter)
	expectNothingSent(t, s, approval.ID)
	expect(t, "refusals", strings.Join(s.refusals(runID), ","), "ineligible,ineligible,starter")
}

func TestAC1AndAC3AnAPIAnswerMeetsTheSameRoleAndStarterCheckAsSlack(t *testing.T) {
	s := newSlackSite(t, shape{})
	runID, approval := startedBy(s, saraName)
	refusedOverTheAPI(t, s, approval.ID, "kim", "", approvers.ErrIneligible)
	refusedOverTheAPI(t, s, approval.ID, saraName, "", approvers.ErrStarter)
	expectNothingSent(t, s, approval.ID)
	expect(t, "refusals", strings.Join(s.refusals(runID), ","), "ineligible,starter")
}

func TestAC1AndAC3ASlackPressMeetsTheSameRoleAndStarterCheck(t *testing.T) {
	s := newSlackSite(t, shape{})
	runID, approval := startedBy(s, saraName)
	s.pressAs(button(channels.PressApprove, kimSlack, approval))
	s.pressAs(button(channels.PressApprove, saraSlack, approval))
	expectNothingSent(t, s, approval.ID)
	expect(t, "refusals", strings.Join(s.refusals(runID), ","), "ineligible,starter")
}

func TestAC2AConsoleAnswerByANameWithTheRoleIsRecordedForThatPersonAndTheWriteRuns(t *testing.T) {
	s := newSlackSite(t, shape{})
	runID, approval := s.waiting()
	s.expectStatus(http.MethodPost, approvePath+approval.ID, consoleAnswer(saraName, "view"), http.StatusOK)
	answered, _ := s.store.Approval(approval.ID)
	if len(answered.Answers) != 1 || answered.Answers[0].By != saraName || answered.Answers[0].Slot != leadRole {
		t.Errorf("got %+v, want sara in the support-lead slot", answered.Answers)
	}
	expect(t, "status", s.engineStatus(runID), store.RunCompleted)
}

func TestAC47ARefusedConsoleAnswerRecordsTheChannelWhoAnsweredAndWhen(t *testing.T) {
	s := newSlackSite(t, shape{})
	runID, approval := s.waiting()
	refusedOverTheAPI(t, s, approval.ID, "kim", "view", approvers.ErrIneligible)
	all, err := s.store.Events(runID, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range all {
		if e.Name != events.NameApprovalAnswerRefused {
			continue
		}
		if e.Value["via"] != "view" || e.Value["channelUser"] != "kim" || e.Timestamp.IsZero() {
			t.Errorf("got %+v at %v, want the channel, kim and the time", e.Value, e.Timestamp)
		}
		return
	}
	t.Error("no approval.answer_refused was recorded")
}
