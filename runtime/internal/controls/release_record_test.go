package controls_test

import (
	"encoding/json"
	"log/slog"
	"slices"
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
	if !slices.Equal(got.Named, ids) {
		t.Errorf("the record of %s names %v, want %v", action, got.Named, ids)
	}
	return got
}

// written is a record as the controls answer and the stores write it.
func written(t *testing.T, record store.ControlRecord) string {
	t.Helper()
	text, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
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
			} else if text := written(t, got); !strings.Contains(text, `"runs":0,"named":["`+held[0]+`"]`) {
				t.Errorf("the second %s is written as %s, want its 0 and the named run", action, text)
			}
		})
	}
}

// AC-1: a release or cancel of every held run names none, so its record differs from one that named runs.
func TestAC1AControlOfEveryHeldRunNamesNone(t *testing.T) {
	for _, action := range []string{store.ControlRelease, store.ControlCancel} {
		t.Run(action, func(t *testing.T) {
			s, kept, _, _ := waitingRuns(t, 2)
			for _, want := range []int{2, 0} {
				got := recorded(t, s, kept, action)
				if text := written(t, got); got.Runs != want || strings.Contains(text, "named") {
					t.Errorf("%s of every held run is %s, want %d runs and no name", action, text, want)
				}
			}
		})
	}
}

// AC-1: a refused release says which runs it named, and no count. A person with no right to it names a few at most.
func TestAC1ARefusedReleaseKeepsTheRunsItNamed(t *testing.T) {
	s, kept, held, _ := waitingRuns(t, 1)
	if err := apply(t, s, store.ControlEmergencyStop); err != nil {
		t.Fatal(err)
	}
	named := append([]string{"run_\x1b[2J"}, slices.Repeat(held, 30)...)
	req := controls.Request{Action: store.ControlRelease, Who: operator, Revision: -1, Runs: named}
	if _, err := s.Apply(req); err == nil {
		t.Fatal("a release under Emergency stop passed")
	}
	if err := s.Refuse(req, "not yours"); err == nil {
		t.Fatal("a refusal gave no error")
	}
	records, err := kept.ControlRecords(2)
	if err != nil || len(records) != 2 || len(records[0].Named) != 20 || len(records[1].Named) != 31 {
		t.Fatalf("the refused releases are %+v (%v), want 20 and 31 names", records, err)
	}
	text := written(t, records[1])
	if !strings.Contains(text, `"named":["run_[2J","`+held[0]+`"`) || strings.Contains(text, `"runs"`) {
		t.Errorf("a refused release is written as %s, want the names without control characters and no count", text)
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
