package server_test

import (
	"net/http"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/controls"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// AC-25: a repeat key under Pause queues one run, and a call refused under Stop starts fresh after Undo stop.
func TestAC25ARepeatKeyQueuesOneRunUnderPauseAndARefusedCallStartsFreshAfterUndoStop(t *testing.T) {
	s, _ := controlledSite(t)
	s.expectStatus(http.MethodPost, controls.Path+"/pause", `{}`, http.StatusOK)
	first := field(t, s.fetchKeyed("/support/refunds", keys.DevKey, ticketInput(), "order-1").body, "runId")
	again := field(t, s.fetchKeyed("/support/refunds", keys.DevKey, ticketInput(), "order-1").body, "runId")
	if first == "" || again != first {
		t.Fatalf("a redelivery under pause gave %q after %q", again, first)
	}
	queued, _ := s.store.Runs(store.RunQueued)
	expect(t, "runs queued for later", len(queued), 1)
	s.expectStatus(http.MethodPost, controls.Path+"/stop", `{}`, http.StatusOK)
	refused := s.fetchKeyed("/support/refunds", keys.DevKey, ticketInput(), "order-2")
	expect(t, "a call under stop", refused.status, http.StatusServiceUnavailable)
	s.expectStatus(http.MethodPost, controls.Path+"/undoStop", `{}`, http.StatusOK)
	fresh := s.fetchKeyed("/support/refunds", keys.DevKey, ticketInput(), "order-2")
	if fresh.status != http.StatusAccepted || field(t, fresh.body, "runId") == "" {
		t.Errorf("the retry after undo stop gave %d %s", fresh.status, fresh.body)
	}
}

// AC-45: a schedule time in the second a control is applied has exactly one outcome.
func TestAC45AScheduleTimeInTheSecondOfAControlHasExactlyOneOutcome(t *testing.T) {
	route := entries.Route{Kind: entries.KindSchedule, Agent: agentName, Address: "every hour"}
	for _, moves := range [][2]string{
		{store.ControlPause, store.ControlStop},
		{store.ControlPause, store.ControlEmergencyStop},
		{store.ControlStop, store.ControlEmergencyStop},
	} {
		s, service := controlledSite(t)
		apply := func(action string) {
			if _, err := service.Apply(controls.Request{Action: action, Who: "ops", Revision: -1}); err != nil {
				t.Error(err)
			}
		}
		apply(moves[0])
		var both sync.WaitGroup
		both.Go(func() { apply(moves[1]) })
		both.Go(func() {
			if err := s.server.Scheduled().StartScheduled(route); err != nil {
				t.Error(err)
			}
		})
		both.Wait()
		runs, _ := s.store.Runs("")
		if len(runs) > 1 || len(runs) == 1 && (runs[0].Status != store.RunSkipped || moves[0] != store.ControlPause) {
			t.Errorf("from %s to %s one schedule time left %+v", moves[0], moves[1], runs)
		}
	}
}

// quietCap is a cap that is always moved as asked.
type quietCap struct{}

func (quietCap) Lower(*int, bool, bool) error { return nil }
func (quietCap) Restore(*int) error           { return nil }
func (quietCap) Forget() error                { return nil }
func (quietCap) Settle() error                { return nil }
func (quietCap) State() string                { return "lowered" }
func (quietCap) Earlier() *int                { return nil }

func TestUnderEmergencyStopAnEventStreamIsAnsweredAtOnceAndNotHeld(t *testing.T) {
	s, service := controlledSite(t)
	service.Cap(quietCap{})
	if err := s.store.CreateRun(store.Run{ID: "run_open", Agent: agentName, Status: store.RunRunning}); err != nil {
		t.Fatal(err)
	}
	s.expectStatus(http.MethodPost, controls.Path+"/emergencyStop", `{}`, http.StatusOK)
	s.expectStatus(http.MethodGet, "/api/runs/run_open/events", "", http.StatusServiceUnavailable)
}
