package storewire_test

import (
	"bytes"
	"context"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/guard/storewire"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

func TestAC22TheGuardFillsOlderRunsInTheBackgroundAndStopsWhenDone(t *testing.T) {
	opened, err := embedded.Open(t.Context(), filepath.Join(t.TempDir(), "baori.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := opened.CreateRun(store.Run{ID: "old", Agent: refundAgent, Created: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if _, err := opened.AppendEvent("old", events.Event{Type: events.TypeRunError, Code: "x"}); err != nil {
		t.Fatal(err)
	}
	storewire.FillRuns(t.Context(), slog.New(slog.DiscardHandler), opened)
	storewire.FillRuns(t.Context(), slog.New(slog.DiscardHandler), memory.New())
	if page, _ := opened.SearchRuns(store.RunQuery{Agent: refundAgent}); len(page.Runs) != 1 {
		t.Fatal("the older run was not filled")
	}
	_ = opened.Close()
	var logs bytes.Buffer
	storewire.FillRuns(context.Background(), slog.New(slog.NewTextHandler(&logs, nil)), opened)
	if !strings.Contains(logs.String(), "fill stopped") {
		t.Fatalf("a fill on a closed store must say it stopped, logs %s", logs.String())
	}
}

// fillsInParts is a store that fills one run a batch until none is left, and says when it is done.
type fillsInParts struct {
	*memory.Store
	left int
	done chan struct{}
}

func (f *fillsInParts) FillRuns(context.Context, int) (int, error) {
	if f.left == 0 {
		close(f.done)
		return 0, nil
	}
	f.left--
	return 1, nil
}

func TestAC22AFillGoesOnBatchByBatchUntilNoRunIsLeft(t *testing.T) {
	held := &fillsInParts{Store: memory.New(), left: 3, done: make(chan struct{})}
	storewire.FillRuns(t.Context(), slog.New(slog.DiscardHandler), held)
	<-held.done
	if held.left != 0 {
		t.Errorf("%d batches are left", held.left)
	}
}
