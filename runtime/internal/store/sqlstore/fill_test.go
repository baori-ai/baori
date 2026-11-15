package sqlstore_test

import (
	"context"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const filledAgent = "refund"

func TestAC22RunsStoredBeforeVersionSixAreFilledInBatchesAndThenFound(t *testing.T) {
	s := open(t)
	defer func() { _ = s.Close() }()
	unfilled(t, s)
	if page, _ := s.SearchRuns(store.RunQuery{Agent: filledAgent}); len(page.Runs) != 0 {
		t.Fatalf("an unfilled run was found by its agent: %v", page.Runs)
	}
	for _, want := range []int{2, 1, 0} {
		if filled, err := s.FillRuns(context.Background(), 2); err != nil || filled != want {
			t.Fatalf("filled %d (%v), want %d", filled, err, want)
		}
	}
	page, err := s.SearchRuns(store.RunQuery{Agent: filledAgent, Code: "model-refused"})
	if err != nil || len(page.Runs) != 3 || page.Runs[0].Cost.Amount != 0.5 || page.Runs[0].Finished.IsZero() {
		t.Fatalf("found %+v (%v)", page.Runs, err)
	}
}

func unfilled(t *testing.T, s store.Store) {
	t.Helper()
	at := events.Stamp{Time: time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)}
	for _, id := range []string{"old1", "old2", "old3"} {
		if err := s.CreateRun(store.Run{ID: id, Agent: filledAgent, Status: store.RunFailed, Created: at.Time}); err != nil {
			t.Fatal(err)
		}
		for _, event := range []store.Event{
			{Type: events.TypeCustom, Name: events.NameModelAttempt, Timestamp: at, Value: map[string]any{
				"cost": &events.Cost{Money: &plan.Money{Amount: 0.5, Currency: "EUR"}, TokensIn: 3},
			}},
			{Type: events.TypeRunError, Code: "model-refused", Timestamp: at},
		} {
			if _, err := s.AppendEvent(id, event); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestFR32AFillOnAClosedStoreFailsAndFillsNothing(t *testing.T) {
	if filled, err := closed(t).FillRuns(context.Background(), 5); err == nil || filled != 0 {
		t.Fatalf("filled %d (%v)", filled, err)
	}
}

func TestAC27SearchMarksOlderRunsAsStillBeingFilledUntilTheFillEnds(t *testing.T) {
	s := open(t)
	defer func() { _ = s.Close() }()
	unfilled(t, s)
	at := time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)
	if err := s.CreateRun(store.Run{ID: "new", Agent: filledAgent, Created: at}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AppendEvent("new", store.Event{Type: events.TypeRunStarted, Agent: filledAgent}); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		batch   int
		filling bool
	}{{0, true}, {2, true}, {1, false}} {
		if _, err := s.FillRuns(context.Background(), step.batch); err != nil {
			t.Fatal(err)
		}
		page, err := s.SearchRuns(store.RunQuery{Agent: filledAgent})
		if err != nil || page.Filling != step.filling || page.Runs[0].ID != "new" {
			t.Fatalf("after a batch of %d: %+v (%v)", step.batch, page, err)
		}
	}
}

func TestAC25AUsageAppendedTwiceAddsToTheRunsCostOnce(t *testing.T) {
	s := open(t)
	defer func() { _ = s.Close() }()
	if err := s.CreateRun(store.Run{ID: "twice", Agent: filledAgent, Created: time.Unix(70, 0)}); err != nil {
		t.Fatal(err)
	}
	usage := store.Event{Type: events.TypeCustom, Name: events.NameModelAttempt, Value: map[string]any{
		"attempt": 1, "cost": &events.Cost{Money: &plan.Money{Amount: 0.5, Currency: "EUR"}},
	}}
	for _, event := range []store.Event{{Type: events.TypeRunStarted, Agent: filledAgent}, usage, usage} {
		if _, err := s.AppendEvent("twice", event); err != nil {
			t.Fatal(err)
		}
	}
	if page, err := s.SearchRuns(store.RunQuery{}); err != nil || page.Runs[0].Cost.Amount != 0.5 {
		t.Fatalf("page %+v (%v)", page, err)
	}
}
