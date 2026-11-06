package server_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store"
)

type listedRun struct {
	ID               string   `json:"id"`
	Agent            string   `json:"agent"`
	State            string   `json:"state"`
	DurationMs       int64    `json:"durationMs"`
	Spend            *float64 `json:"spend"`
	PendingApprovals int      `json:"pendingApprovals"`
}

func (s *site) listRuns() []listedRun {
	s.t.Helper()
	var listed struct {
		Runs []listedRun `json:"runs"`
	}
	answer := s.expectStatus(http.MethodGet, "/api/runs", "", http.StatusOK)
	if err := json.Unmarshal([]byte(answer), &listed); err != nil {
		s.t.Fatalf("decoding %s: %v", answer, err)
	}
	return listed.Runs
}

func (s *site) seedRun(id string, created time.Time) {
	s.t.Helper()
	run := store.Run{ID: id, Agent: agentName, Status: store.RunCompleted, Created: created, Plan: []byte(`{}`)}
	if err := s.store.CreateRun(run); err != nil {
		s.t.Fatalf("creating a run: %v", err)
	}
}

// @obligation AC-15
func TestTheRunListOfNoRunsIsEmptyNotNull(t *testing.T) {
	s := newSite(t)
	answer := s.expectStatus(http.MethodGet, "/api/runs", "", http.StatusOK)
	expect(t, "an empty list", answer, "{\"runs\":[]}\n")
}

// @obligation AC-15
func TestTheRunListIsBoundedAndNewestFirst(t *testing.T) {
	s := newSite(t)
	start := time.UnixMilli(1793714400000)
	for i := range 120 {
		s.seedRun(fmt.Sprintf("run_%03d", i), start.Add(time.Duration(i)*time.Second))
	}
	runs := s.listRuns()
	expect(t, "the bound", len(runs), 100)
	expect(t, "the newest", runs[0].ID, "run_119")
	expect(t, "the last kept", runs[99].ID, "run_020")
}

// @obligation AC-15
func TestEqualStartTimesKeepAStableOrder(t *testing.T) {
	s := newSite(t)
	start := time.UnixMilli(1793714400000)
	for _, id := range []string{"run_a", "run_b", "run_c"} {
		s.seedRun(id, start)
	}
	first, second := s.listRuns(), s.listRuns()
	for i := range first {
		expect(t, "the same order", first[i].ID, second[i].ID)
	}
	expect(t, "the last started first", first[0].ID, "run_c")
}

// @obligation AC-15
func TestAWaitingRunShowsItsPendingCount(t *testing.T) {
	s := newSite(t)
	runID := s.startRefund()
	s.engine.Wait()
	runs := s.listRuns()
	expect(t, "one run", len(runs), 1)
	expect(t, "the run", runs[0].ID, runID)
	expect(t, "the agent", runs[0].Agent, agentName)
	expect(t, "the state", runs[0].State, store.RunWaiting)
	expect(t, "the pending count", runs[0].PendingApprovals, 1)
}

// @obligation AC-15
func TestSummarizeReadsDurationAndSpendFromTheEvents(t *testing.T) {
	start := time.UnixMilli(1793714400000)
	run := store.Run{ID: "run_x", Agent: agentName, Status: store.RunCompleted, Created: start}
	finish := events.Stamp{Time: start.Add(62 * time.Second)}
	amount := plan.Money{Amount: 0.0035, Currency: "EUR"}
	row := server.Summarize(run, []events.Event{
		{Type: events.TypeRunStarted, Timestamp: events.Stamp{Time: start}},
		events.Custom(events.NameCostUpdated, map[string]any{
			"runTotal": map[string]any{"money": map[string]any{"amount": 0.001, "currency": "EUR"}},
		}),
		{Type: events.TypeRunFinished, Timestamp: finish, Cost: &events.Cost{Money: &amount}},
	})
	expect(t, "the duration", row.DurationMs, int64(62000))
	expect(t, "the spend", *row.Spend, 0.0035)
	expect(t, "the currency", row.Currency, "EUR")
	unfinished := server.Summarize(run, []events.Event{
		events.Custom(events.NameCostUpdated, map[string]any{"runTotal": &events.Cost{Money: &amount}}),
	})
	expect(t, "the total so far", *unfinished.Spend, 0.0035)
	nothing := server.Summarize(run, nil)
	expect(t, "no spend", nothing.Spend == nil, true)
}

func TestReadingARunGivesThePlanItStartedOn(t *testing.T) {
	s := newSite(t)
	runID := s.startRefund()
	s.engine.Wait()
	var answer struct {
		Plan struct {
			Agent  string `json:"agent"`
			Module string `json:"module"`
		} `json:"plan"`
	}
	text := s.expectStatus(http.MethodGet, "/api/runs/"+runID, "", http.StatusOK)
	if err := json.Unmarshal([]byte(text), &answer); err != nil {
		t.Fatalf("decoding: %v", err)
	}
	expect(t, "the agent", answer.Plan.Agent, agentName)
	expect(t, "the module", answer.Plan.Module, "support")
}
