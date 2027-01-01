package controls_test

import (
	"log/slog"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/approvers/approverstest"
	"github.com/baori-ai/baori/runtime/internal/controls"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

// waitingRuns gives a service whose engine is the real one, with runs that wait for a person, held by an emergency stop
// that is undone again, and a last run started after it, which waits and was never held.
func waitingRuns(t *testing.T, held int) (*controls.Service, store.Controls, []string, string) {
	t.Helper()
	runs := memory.New()
	made, err := controls.New(runs, fixed{})
	if err != nil {
		t.Fatal(err)
	}
	e := engine.New(engine.Options{
		Store: runs, Worker: workertest.New(), Hub: events.NewHub(), Logger: slog.New(slog.DiscardHandler),
		Approvers: approverstest.Shop(), Controls: made,
	})
	t.Cleanup(e.Close)
	made.Effect(e.Effects())
	asks, err := plan.Decode(strings.NewReader(`{"plan":1,"agent":"demo","version":"1.0.0","input":{},"steps":[` +
		`{"id":"ask","kind":"approval","approvers":["lead"],"via":{"email":true}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	begin := func() string {
		id, err := e.Start(engine.StartRequest{Plan: asks})
		if err != nil {
			t.Fatal(err)
		}
		e.Wait()
		return id
	}
	ids := []string{}
	for range held {
		ids = append(ids, begin())
	}
	for _, action := range []string{store.ControlEmergencyStop, store.ControlUndoEmergencyStop} {
		if err := apply(t, made, action); err != nil {
			t.Fatal(err)
		}
	}
	return made, runs, ids, begin()
}

// recorded applies a control that names runs and gives the record of it. The answer to the person must be a success.
func recorded(
	t *testing.T, s *controls.Service, kept store.Controls, action string, ids ...string,
) store.ControlRecord {
	t.Helper()
	if _, err := s.Apply(controls.Request{Action: action, Who: operator, Revision: -1, Runs: ids}); err != nil {
		t.Fatalf("%s gave the person %v, want a success", action, err)
	}
	records, err := kept.ControlRecords(1)
	if err != nil || len(records) != 1 {
		t.Fatalf("the last record is %+v (%v)", records, err)
	}
	got := records[0]
	if got.Action != action || got.Outcome != store.ControlApplied || got.Who != operator || got.At.IsZero() {
		t.Errorf("the record of %s is %+v", action, got)
	}
	return got
}

// AC-1 AC-2: a second release or cancel of the same run is a success for the person, and its record says 0 runs.
func TestAC1AC2ASecondReleaseOrCancelRecordsNoRun(t *testing.T) {
	for _, action := range []string{store.ControlRelease, store.ControlCancel} {
		t.Run(action, func(t *testing.T) {
			s, kept, held, _ := waitingRuns(t, 1)
			if got := recorded(t, s, kept, action, held...); got.Runs != 1 {
				t.Errorf("the first %s recorded %d runs, want 1", action, got.Runs)
			}
			if got := recorded(t, s, kept, action, held...); got.Runs != 0 {
				t.Errorf("the second %s recorded %d runs, want 0", action, got.Runs)
			}
		})
	}
}

// AC-3: of a held run, a run that is not held, and the held run named again, one run is recorded.
func TestAC3AListCountsTheHeldRunOnceAndNotTheOther(t *testing.T) {
	for _, action := range []string{store.ControlRelease, store.ControlCancel} {
		t.Run(action, func(t *testing.T) {
			s, kept, held, other := waitingRuns(t, 1)
			if got := recorded(t, s, kept, action, held[0], other, held[0]); got.Runs != 1 {
				t.Errorf("%s recorded %d runs, want 1", action, got.Runs)
			}
		})
	}
}
