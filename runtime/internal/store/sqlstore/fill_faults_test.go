package sqlstore_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
)

func reopened(t *testing.T, path string, between func()) *embedded.Store {
	t.Helper()
	s := sealedAt(t, path, sealerOf(t, 1))
	if err := s.CreateRun(inputRun()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AppendEvent("r1", usageOf(0.5)); err != nil {
		t.Fatal(err)
	}
	if err := s.AsBeforeSix("r1"); err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	between()
	reopened := sealedAt(t, path, nil)
	t.Cleanup(func() { _ = reopened.Close() })
	return reopened
}

func filledCost(t *testing.T, s *embedded.Store, want float64) {
	t.Helper()
	if filled, err := s.FillRuns(context.Background(), 5); err != nil || filled != 1 {
		t.Fatalf("filled %d (%v)", filled, err)
	}
	page, err := s.SearchRuns(store.RunQuery{})
	if err != nil || page.Filling || len(page.Runs) != 1 || page.Runs[0].Cost.Amount != want {
		t.Fatalf("found %+v (%v)", page, err)
	}
}

func TestTD01M7GNXVF63JARunWhoseInputDoesNotOpenIsFilledFromItsEvents(t *testing.T) {
	path := filepath.Join(t.TempDir(), "baori.db")
	filledCost(t, reopened(t, path, func() {}), 0.5)
}

func TestTD01M7GNXVF63JARunWhoseEventsDoNotReadIsFilledWithWhatIsKnown(t *testing.T) {
	path := filepath.Join(t.TempDir(), "baori.db")
	s := reopened(t, path, func() {
		if _, err := rawOver(t, path).ExecContext(t.Context(), `UPDATE events SET doc = '{'`); err != nil {
			t.Fatal(err)
		}
	})
	filledCost(t, s, 0)
}

func TestTD01M7GNXVF63JAFillCancelledBeforeItsWriteLeavesTheRunUnfilled(t *testing.T) {
	s := open(t)
	defer func() { _ = s.Close() }()
	unfilled(t, s)
	ctx, cancel := context.WithCancel(context.Background())
	s.HookFill(func(string) { cancel() })
	if filled, err := s.FillRuns(ctx, 1); err == nil || filled != 0 {
		t.Fatalf("filled %d (%v)", filled, err)
	}
	if page, err := s.SearchRuns(store.RunQuery{}); err != nil || !page.Filling {
		t.Fatalf("found %+v (%v)", page, err)
	}
}
