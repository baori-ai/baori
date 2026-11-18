package server_test

import (
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/controls"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

// controlledSite is a site whose engine and API obey the controls of its store, as guard serve wires them.
func controlledSite(t *testing.T) (*site, *controls.Service) {
	t.Helper()
	var service *controls.Service
	stub := workertest.New()
	s := newSiteWith(t, func(options *server.Options) {
		made, err := controls.New(options.Store, instantClock{})
		if err != nil {
			t.Fatal(err)
		}
		e := engine.New(engine.Options{
			Store: options.Store, Worker: stub, Hub: options.Hub, Clock: instantClock{},
			Logger: slog.New(slog.DiscardHandler), Controls: made, Memory: shopMemory(), Knowledge: shopKnowledge(),
		})
		t.Cleanup(e.Close)
		made.Effect(e)
		options.Engine, options.Controls, service = e, made, made
	})
	s.stub = stub
	stub.On("", workertestOutput(refundOutput(true)))
	scriptRefund(stub)
	return s, service
}

func TestAC1AC6ANewRunIsQueuedUnderPauseAndRefusedWith503UnderStop(t *testing.T) {
	s, _ := controlledSite(t)
	s.expectStatus(http.MethodPost, "/api/controls/pause", `{"reason":"a deploy"}`, http.StatusOK)
	runID := s.startRefund()
	expect(t, "status under pause", s.status(runID), store.RunQueued)
	s.expectStatus(http.MethodPost, "/api/controls/stop", `{}`, http.StatusOK)
	expect(t, "a queued run under stop", s.status(runID), store.RunStopped)
	answer := s.expectStatus(http.MethodPost, "/api/runs", ticketBody(), http.StatusServiceUnavailable)
	if !strings.Contains(answer, "Stop is in force on this guard") {
		t.Errorf("the refusal reads %s", answer)
	}
	if runs, _ := s.store.Runs(""); len(runs) != 1 {
		t.Errorf("a refused run was stored: %d runs", len(runs))
	}
	read := s.expectStatus(http.MethodGet, "/api/controls", "", http.StatusOK)
	if !strings.Contains(read, `"who":"dev"`) || !strings.Contains(read, `"records"`) {
		t.Errorf("the operator read %s", read)
	}
	s.expectStatus(http.MethodPost, "/api/controls/pause", `{}`, http.StatusConflict)
}

func TestAC4AC9AC34AScheduleTimeIsSkippedUnderPauseAndStartsNothingUnderStop(t *testing.T) {
	s, service := controlledSite(t)
	route := entries.Route{Kind: entries.KindSchedule, Agent: "refund", Address: "every hour"}
	apply := func(action string) {
		if _, err := service.Apply(controls.Request{Action: action, Who: "ops", Revision: -1}); err != nil {
			t.Fatal(err)
		}
	}
	apply(store.ControlPause)
	if err := s.server.Scheduled().StartScheduled(route); err != nil {
		t.Fatal(err)
	}
	skipped, _ := s.store.Runs(store.RunSkipped)
	if len(skipped) != 1 || !strings.Contains(skipped[0].Reason, "Pause is in force") {
		t.Fatalf("under pause the schedule left %+v", skipped)
	}
	apply(store.ControlStop)
	sync := entries.Route{Kind: entries.KindSync, Agent: "refund", Set: "faq"}
	for _, r := range []entries.Route{route, sync} {
		if err := s.server.Scheduled().StartScheduled(r); err != nil {
			t.Fatal(err)
		}
	}
	if runs, _ := s.store.Runs(""); len(runs) != 1 {
		t.Errorf("under stop a schedule time left %d runs", len(runs))
	}
}
