package sqlstore_test

import (
	"context"
	"runtime"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
)

const (
	filledAgent = "refund"
	firstOld    = "old1"
	euro        = "EUR"
)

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

func unfilled(t *testing.T, s *embedded.Store) {
	t.Helper()
	at := events.Stamp{Time: time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)}
	for _, id := range []string{firstOld, "old2", "old3"} {
		if err := s.CreateRun(store.Run{ID: id, Agent: filledAgent, Status: store.RunFailed, Created: at.Time}); err != nil {
			t.Fatal(err)
		}
		if err := s.AsBeforeSix(id); err != nil {
			t.Fatal(err)
		}
		for _, event := range []store.Event{
			usageOf(0.5),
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
		"attempt": 1, "cost": &events.Cost{Money: &plan.Money{Amount: 0.5, Currency: euro}},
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

func usageOf(amount float64) store.Event {
	return store.Event{Type: events.TypeCustom, Name: events.NameModelAttempt, Value: map[string]any{
		"cost": &events.Cost{Money: &plan.Money{Amount: amount, Currency: euro}},
	}}
}

func queued(t *testing.T, s *embedded.Store, write func() error) chan error {
	t.Helper()
	done, waits := make(chan error, 1), s.Waits()
	go func() { done <- write() }()
	for s.Waits() == waits {
		runtime.Gosched()
	}
	return done
}

func TestTD01M7GNXVF63JAUsageAppendedWhileItsRunIsFilledIsCountedInTheCost(t *testing.T) {
	s := open(t)
	defer func() { _ = s.Close() }()
	unfilled(t, s)
	var appended chan error
	s.HookFill(func(id string) {
		if id == firstOld {
			appended = queued(t, s, func() error { _, err := s.AppendEvent(id, usageOf(0.25)); return err })
		}
	})
	if filled, err := s.FillRuns(context.Background(), 1); err != nil || filled != 1 {
		t.Fatalf("filled %d (%v)", filled, err)
	}
	if err := <-appended; err != nil {
		t.Fatal(err)
	}
	page, err := s.SearchRuns(store.RunQuery{Agent: filledAgent})
	if err != nil || len(page.Runs) != 1 || page.Runs[0].Cost.Amount != 0.75 {
		t.Fatalf("found %+v (%v)", page.Runs, err)
	}
}

func TestTD01M7GNXVF63JARunFilledByItsOwnStartBeforeItsTurnIsLeftAsItsStartWroteIt(t *testing.T) {
	s := open(t)
	defer func() { _ = s.Close() }()
	unfilled(t, s)
	var started chan error
	s.HookFill(func(id string) {
		if id == firstOld {
			started = queued(t, s, func() error {
				_, err := s.AppendEvent("old2", store.Event{Type: events.TypeRunStarted, Agent: "resumed"})
				return err
			})
		}
	})
	if filled, err := s.FillRuns(context.Background(), 2); err != nil || filled != 2 {
		t.Fatalf("filled %d (%v)", filled, err)
	}
	if err := <-started; err != nil {
		t.Fatal(err)
	}
	if page, err := s.SearchRuns(store.RunQuery{Agent: "resumed"}); err != nil || len(page.Runs) != 1 ||
		page.Runs[0].Cost.Amount != 0.5 {
		t.Fatalf("found %+v (%v)", page.Runs, err)
	}
}
