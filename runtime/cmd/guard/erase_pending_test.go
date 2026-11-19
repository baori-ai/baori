package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/runfolder"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/checkpoints"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

// endedWithPending gives a store holding an ended run whose erasure waited, with a checkpoint, and its folders.
func endedWithPending(t *testing.T) (*memory.Store, checkpoints.Book, runfolder.Indexer) {
	t.Helper()
	ctx := context.Background()
	runs := memory.New()
	run := store.Run{ID: "run_waited", Agent: "walk", Status: store.RunCompleted, Input: map[string]any{"who": "Ann"}}
	if err := runs.CreateRun(run); err != nil {
		t.Fatal(err)
	}
	book := checkpoints.NewInside()
	cp := checkpoints.Checkpoint{Run: run.ID, Loop: "walk", Carried: []byte(`"Ann"`), Status: checkpoints.Running}
	if err := book.Save(ctx, cp, nil); err != nil {
		t.Fatal(err)
	}
	folders := runfolder.Indexer{Folder: runfolder.NewInside(), Runs: runs, EraseRun: runs.EraseContent, Loops: book}
	if err := folders.Hold(ctx, run.ID, "owner", time.Unix(0, 0)); err != nil {
		t.Fatal(err)
	}
	return runs, book, folders
}

func TestAC30TheGuardFinishesAnErasureThatWaitedForARunThatEndedAsItStarts(t *testing.T) {
	ctx := context.Background()
	runs, book, folders := endedWithPending(t)
	finishedErasures(ctx, serving{}, folders, runs)
	if run, _, _ := runs.LoadRun("run_waited"); run.Input != nil {
		t.Fatalf("the ended run still holds %v", run.Input)
	}
	if _, found, _ := book.Checkpoint(ctx, "run_waited", "walk"); found {
		t.Fatal("the ended run's checkpoint is still kept")
	}
	if _, err := folders.Folder.Get(ctx, "run_waited", runfolder.Pending); !errors.Is(err, runfolder.ErrNotFound) {
		t.Fatalf("the erasure is still waiting: %v", err)
	}
}

func TestAC30AnErasureTheGuardCannotFinishAsItStartsIsLoggedAndStaysWaiting(t *testing.T) {
	ctx := context.Background()
	runs, _, folders := endedWithPending(t)
	folders.EraseRun = func(string) error { return errors.New("the store is down") }
	var log bytes.Buffer
	finishedErasures(ctx, serving{logger: slog.New(slog.NewTextHandler(&log, nil))}, folders, runs)
	if !strings.Contains(log.String(), "could not be finished") {
		t.Fatalf("the log says %q", log.String())
	}
	if _, err := folders.Folder.Get(ctx, "run_waited", runfolder.Pending); err != nil {
		t.Fatalf("the erasure no longer waits: %v", err)
	}
}
