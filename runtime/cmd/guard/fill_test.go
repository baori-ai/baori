package main

import (
	"bytes"
	"context"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	fillRuns(t.Context(), slog.New(slog.DiscardHandler), opened)
	fillRuns(t.Context(), slog.New(slog.DiscardHandler), memory.New())
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if page, _ := opened.SearchRuns(store.RunQuery{Agent: refundAgent}); len(page.Runs) == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if page, _ := opened.SearchRuns(store.RunQuery{Agent: refundAgent}); len(page.Runs) != 1 {
		t.Fatal("the older run was not filled")
	}
	_ = opened.Close()
	var logs bytes.Buffer
	stopped, cancel := context.WithCancel(context.Background())
	fillRuns(stopped, slog.New(slog.NewTextHandler(&logs, nil)), opened)
	cancel()
	time.Sleep(50 * time.Millisecond)
	if logs.Len() > 0 && !strings.Contains(logs.String(), "fill stopped") {
		t.Fatalf("logs %s", logs.String())
	}
}
