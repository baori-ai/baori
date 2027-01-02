package server_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/knowledge/syncs"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/store/storetest"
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

func TestTheRunListOfNoRunsIsEmptyNotNull(t *testing.T) {
	s := newSite(t)
	answer := s.expectStatus(http.MethodGet, "/api/runs", "", http.StatusOK)
	expect(t, "an empty list", answer, "{\"runs\":[]}\n")
}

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

// AC-1001 (P2-06): a knowledge sync run is recorded as agent knowledge:<set>, and the run search finds it by that
// name, on the memory store and on the embedded SQL store whatever BAORI_TEST_STORE chooses (AC-129 of change 199).
func TestAC1001AKnowledgeSyncRunIsFoundByItsAgentNameAndStillOnlyByWhoMaySeeIt(t *testing.T) {
	t.Run("AC-129 on the memory store", func(t *testing.T) {
		kept := storetest.OpenNamed(t, storetest.Memory)
		if _, ok := kept.(*memory.Store); !ok {
			t.Fatalf("the memory case runs on %T", kept)
		}
		findsTheSyncRun(t, kept)
	})
	t.Run("AC-129 on the embedded SQL store", func(t *testing.T) {
		kept := storetest.OpenNamed(t, storetest.Embedded)
		if _, ok := kept.(*embedded.Store); !ok {
			t.Fatalf("the embedded case runs on %T", kept)
		}
		findsTheSyncRun(t, kept)
	})
}

// findsTheSyncRun checks the run search on one store finds a knowledge sync run by its agent name, for who may see it.
func findsTheSyncRun(t *testing.T, kept store.Store) {
	t.Helper()
	s, _, _ := routedSiteOn(t, kept, false)
	sync := store.Run{
		ID: "run_sync", Agent: syncs.AgentPrefix + "policies", Status: store.RunCompleted,
		Created: time.UnixMilli(1793714400000), Plan: []byte(`{}`),
	}
	if err := s.store.CreateRun(sync); err != nil {
		t.Fatal(err)
	}
	s.seedRun("run_triage", time.UnixMilli(1793714401000))
	found := s.fetch(http.MethodGet, "/api/runs?agent=knowledge:policies", s.keys.ops, "")
	var page struct {
		Runs []listedRun `json:"runs"`
	}
	if err := json.Unmarshal([]byte(found.body), &page); err != nil || found.status != http.StatusOK ||
		len(page.Runs) != 1 || page.Runs[0].ID != "run_sync" || page.Runs[0].Agent != "knowledge:policies" {
		t.Fatalf("the sync run search answered %d %s (%v)", found.status, found.body, err)
	}
	scoped := s.fetch(http.MethodGet, "/api/runs?agent=knowledge:policies", s.keys.refundOnly, "")
	if scoped.status != http.StatusOK || strings.Contains(scoped.body, "run_sync") {
		t.Fatalf("a key that may not see the sync run still found it: %d %s", scoped.status, scoped.body)
	}
	refusesEveryOtherPrefix(t, s)
}

// refusesEveryOtherPrefix checks an agent filter with an empty set, a capital, another prefix or the prefix twice is
// refused with the sentence that names the knowledge: prefix.
func refusesEveryOtherPrefix(t *testing.T, s *site) {
	t.Helper()
	for _, query := range []string{
		"agent=knowledge:", "agent=Knowledge:policies", "agent=other:policies", "agent=knowledge:knowledge:x",
	} {
		refused := s.fetch(http.MethodGet, "/api/runs?"+query, s.keys.ops, "")
		if refused.status != http.StatusBadRequest || !strings.Contains(refused.body, "or knowledge: and a set name") {
			t.Fatalf("%s answered %d %s", query, refused.status, refused.body)
		}
	}
}

// @obligation AC-25
// TestAC25EveryRunListAnswersUTC proves a run started on a server in Amsterdam time reads the same moment, in UTC, in
// the plain list and in a filtered one.
func TestAC25EveryRunListAnswersUTC(t *testing.T) {
	s := newSite(t)
	s.seedRun("run_winter", time.Date(2026, 12, 30, 10, 34, 0, 0, time.FixedZone("CET", 3600)))
	for _, path := range []string{runsPath, runsPath + "?status=completed", runsPath + "?agent=" + agentName} {
		answer := s.expectStatus(http.MethodGet, path, "", http.StatusOK)
		expect(t, "the start in "+path, strings.Contains(answer, `"created":"2026-12-30T09:34:00Z"`), true)
	}
}
