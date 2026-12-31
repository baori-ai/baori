package server_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/approvers/approverstest"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

type movedClock struct {
	moved atomic.Int64
}

func (c *movedClock) Now() time.Time {
	return time.UnixMilli(1793714400000).Add(time.Duration(c.moved.Load()))
}

func (*movedClock) Sleep(context.Context, time.Duration) error { return nil }

// lateSite is the example refund plan behind the real API, on a clock the test moves.
func lateSite(t *testing.T) (*site, *movedClock) {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS("../../../packages/contract/examples/refund"), "plan.json")
	if err != nil {
		t.Fatalf("reading the example plan: %v", err)
	}
	s := &site{t: t, stub: workertest.New(), store: memory.New(), files: fstest.MapFS{refundFile: {Data: data}}}
	clock := &movedClock{}
	hub := events.NewHub()
	logger := slog.New(slog.DiscardHandler)
	s.engine = engine.New(engine.Options{
		Approvers: approverstest.Shop(),
		Store:     s.store, Worker: s.stub, Hub: hub, Clock: clock, Logger: logger,
		Memory: shopMemory(), Knowledge: shopKnowledge(),
	})
	t.Cleanup(s.engine.Close)
	plans := server.NewPlans(s.files, s.engine.Check)
	if err := plans.Reload(); err != nil {
		t.Fatalf("loading plans: %v", err)
	}
	s.server = server.New(server.Options{
		Entries: refundRoutes(t), Engine: s.engine, Store: s.store, Hub: hub, Plans: plans, Logger: logger,
	})
	web := httptest.NewServer(s.server.Handler())
	t.Cleanup(web.Close)
	s.url = web.URL
	scriptRefund(s.stub)
	return s, clock
}

func TestEveryLateAnswerAnswersConflictWithTheSentence(t *testing.T) {
	s, clock := lateSite(t)
	runID := s.startRefund()
	s.engine.Wait()
	id := s.pendingID()
	clock.moved.Store(int64(48 * time.Hour))
	want := "approval " + id + ": the time to answer ran out at 2026-11-05T14:00:00Z, and the run stopped"
	bodies := []string{
		`{"decision":"approved","by":"a","revision":1}`,
		`{"decision":"declined","by":"a","revision":1}`,
		`{"decision":"approved","by":"a","revision":1}`,
		`{"decision":"approved","by":"a","revision":9}`,
		`{"decision":"approved","by":"a","revision":1,"change":{"amount":99999}}`,
	}
	for _, body := range bodies {
		answer := s.expectStatus(http.MethodPost, "/api/approvals/"+id, body, http.StatusConflict)
		expect(t, "sentence", field(t, answer, "error"), want)
		s.engine.Wait()
	}
	expect(t, "status", s.engineStatus(runID), store.RunStopped)
}

func TestARefusedAnswerStatesTheRuleWithNoPrefixOrID(t *testing.T) {
	s, _ := lateSite(t)
	s.startRefund()
	s.engine.Wait()
	id := s.pendingID()
	body := `{"decision":"approved","by":"a","revision":1,"change":{"amount":99999}}`
	answer := s.expectStatus(http.MethodPost, "/api/approvals/"+id, body, http.StatusBadRequest)
	said := field(t, answer, "error")
	if !strings.HasPrefix(said, store.ErrRaised.Error()) || strings.Contains(said, id) {
		t.Errorf("the sentence carries its wrapping: %q", said)
	}
}

func TestTheApprovalListCarriesTheDeadline(t *testing.T) {
	s, clock := lateSite(t)
	s.startRefund()
	s.engine.Wait()
	answer := s.expectStatus(http.MethodGet, "/api/approvals", "", http.StatusOK)
	deadline := clock.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
	if !strings.Contains(answer, `"expiresAt":"`+deadline+`"`) {
		t.Errorf("got %s, want expiresAt %s", answer, deadline)
	}
	millis := strconv.FormatInt(clock.Now().Add(48*time.Hour).UnixMilli(), 10)
	if !strings.Contains(s.requestedEvent(), `"expiresAt":`+millis) {
		t.Errorf("got %s, want expiresAt in milliseconds", s.requestedEvent())
	}
}

func (s *site) requestedEvent() string {
	s.t.Helper()
	runs, err := s.store.Runs(store.RunWaiting)
	if err != nil || len(runs) != 1 {
		s.t.Fatalf("got %v, %v, want one waiting run", runs, err)
	}
	found, err := s.store.Events(runs[0].ID, 0)
	if err != nil {
		s.t.Fatalf("events: %v", err)
	}
	for _, event := range found {
		if event.Name == events.NameApprovalRequested {
			return string(asJSON(s.t, event))
		}
	}
	s.t.Fatalf("no approval.requested")
	return ""
}

func asJSON(t *testing.T, value any) []byte {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("encoding: %v", err)
	}
	return data
}

const parkedPlan = `{"plan":1,"agent":"refund","version":"1.0.0",` +
	`"budget":{"run":{"money":{"amount":2,"currency":"EUR"}},` +
	`"park":{"most":{"money":{"amount":10,"currency":"EUR"}},"wait":"1h"}},` +
	`"steps":[{"id":"judge","kind":"code"},{"id":"after","kind":"code"},` +
	`{"id":"pay","kind":"tool","tool":"write-a","access":"write"}]}`

// seedParked keeps a run that waits at its budget on its first step, and gives the path its budget answers go to.
func (s *site) seedParked(id string) string {
	s.t.Helper()
	run := store.Run{
		ID: id, Agent: agentName, Status: store.RunWaiting, Reason: store.ReasonBudget, Plan: []byte(parkedPlan),
		Created: instantClock{}.Now(), ParkedAt: instantClock{}.Now(),
	}
	euros := func(amount float64) *events.Cost {
		return &events.Cost{Money: &plan.Money{Amount: amount, Currency: euroCode}}
	}
	step := store.StepResult{
		Path: "judge", Status: events.StatusWaiting, Parked: "run", ParkedField: "money", Cost: euros(1.5),
		ParkedWorst: euros(1),
	}
	if err := errors.Join(s.store.CreateRun(run), s.store.SaveStep(id, "judge", step)); err != nil {
		s.t.Fatalf("parking a run: %v", err)
	}
	return runsPath + "/" + id + "/budget"
}

const (
	finishBody = `{"finish":true,"by":"sara"}`
	stopBody   = `{"stop":true,"by":"omar"}`
	onlyBy     = `{"by":"sara"}`
)

// @obligation AC-65
func TestAC65OfTwoBudgetAnswersAtOnceOneWinsAndTheOtherIsToldTheRunMovedOn(t *testing.T) {
	s := newSite(t)
	for i := range 10 {
		path := s.seedParked(fmt.Sprintf("run_%d", i))
		bodies := []string{finishBody, stopBody}
		statuses, answers := make([]int, 2), make([]string, 2)
		var both sync.WaitGroup
		for at, body := range bodies {
			both.Go(func() { statuses[at], answers[at] = s.do(http.MethodPost, path, body) })
		}
		both.Wait()
		s.engine.Wait()
		lost := slices.Index(statuses, http.StatusConflict)
		if lost < 0 || statuses[1-lost] != http.StatusOK || !strings.Contains(answers[lost], "already moved on") {
			t.Fatalf("the two answers got %v, %v, want one taken and one told the run moved on", statuses, answers)
		}
		expect(t, "the run", s.engineStatus(fmt.Sprintf("run_%d", i)), store.RunStopped)
	}
}

// @obligation AC-65
func TestAC65ABudgetAnswerIsOneOfRaiseFinishAndStop(t *testing.T) {
	s := newSite(t)
	path := s.seedParked("run_parked")
	for _, body := range []string{
		onlyBy, `{"finish":false,"by":"sara"}`, `{"finish":true}`, `{"finish":true,"stop":true,"by":"sara"}`,
		`{"finish":true,"raise":5,"by":"sara"}`, `{"raise":5,"stop":true,"by":"sara"}`,
	} {
		s.expectStatus(http.MethodPost, path, body, http.StatusBadRequest)
	}
	expect(t, "the run after the bad answers", s.engineStatus("run_parked"), store.RunWaiting)
	answer := s.expectStatus(http.MethodPost, path, finishBody, http.StatusOK)
	if !strings.Contains(answer, `"finishing":true`) || !strings.Contains(answer, `"stopped":false`) {
		t.Errorf("a finish answered %s", answer)
	}
	s.engine.Wait()
	expect(t, "the run after the finish", s.engineStatus("run_parked"), store.RunStopped)
	expect(t, "steps started after it", len(s.stub.CallsTo(workertest.EndpointExecute, "after")), 0)
}

// A stop that finds a sent write with no answer says that the run waits for a word on it, and not that it stopped.
//
// @obligation AC-31 AC-65
func TestAC31AStopThatWaitsForAnOpenWriteDoesNotSayStopped(t *testing.T) {
	s := newSite(t)
	ended := s.expectStatus(http.MethodPost, s.seedParked("run_clear"), stopBody, http.StatusOK)
	expect(t, "the stop with nothing open", strings.TrimSpace(ended),
		`{"runId":"run_clear","status":"stopped","stopped":true,"finishing":false}`)
	path := s.seedParked("run_open")
	op := store.Operation{
		ID: "op_open", RunID: "run_open", Path: "pay", Attempt: 1, Tool: "write-a", Status: store.OpSent,
	}
	if err := s.store.CreateOperation(op); err != nil {
		t.Fatal(err)
	}
	waits := s.expectStatus(http.MethodPost, path, stopBody, http.StatusOK)
	expect(t, "the stop with a write open", strings.TrimSpace(waits),
		`{"runId":"run_open","status":"parked","stopped":false,"finishing":false}`)
	expect(t, "the run", s.engineStatus("run_open"), store.RunParked)
}

// @obligation AC-65
func TestAC65AFinishWithNoRoomForTheStepIsRefusedWithTheRuleAlone(t *testing.T) {
	s := newSite(t)
	path := s.seedParked("run_full")
	step, err := s.store.Step("run_full", "judge")
	if err != nil {
		t.Fatal(err)
	}
	step.ParkedWorst.Money.Amount = 9
	if err := s.store.SaveStep("run_full", "judge", step); err != nil {
		t.Fatal(err)
	}
	said := field(t, s.expectStatus(http.MethodPost, path, finishBody, http.StatusBadRequest), "error")
	if !strings.HasPrefix(said, engine.ErrFinish.Error()) || !strings.Contains(said, "could cost up to") {
		t.Errorf("the refusal says %q", said)
	}
	expect(t, "the run", s.engineStatus("run_full"), store.RunWaiting)
}

// @obligation AC-65
func TestAC65APersonWithoutTheRightCannotAnswerABudget(t *testing.T) {
	s, _, _ := routedSiteIn(t, true)
	path := s.seedParked("run_parked")
	for _, body := range []string{finishBody, stopBody, `{"raise":5,"by":"sara"}`} {
		expect(t, "no key", s.fetch(http.MethodPost, path, "", body).status, http.StatusUnauthorized)
		expect(t, "a key of another agent", s.fetch(http.MethodPost, path, s.keys.other, body).status,
			http.StatusForbidden)
		expect(t, "a person elsewhere who is no operator",
			fromElsewhere(s, http.MethodPost, path, s.keys.desk, body).Code, http.StatusForbidden)
	}
	expect(t, "the run", s.engineStatus("run_parked"), store.RunWaiting)
}
