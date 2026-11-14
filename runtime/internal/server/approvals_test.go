package server_test

import (
	"context"
	"encoding/json"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/approvers/approverstest"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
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
