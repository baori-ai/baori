package engine_test

import (
	"context"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store"
)

func TestAC6Acceptance20ARunAnotherPartOfTheGuardOwnsIsHandedToItWhenFoundRunning(t *testing.T) {
	b := newBench(t)
	b.engine.Close()
	for _, run := range []store.Run{
		{ID: "run_sync", Agent: "knowledge:policies", Mode: "sync", Status: store.RunRunning},
		{ID: "run_done", Agent: "knowledge:policies", Mode: "sync", Status: store.RunCompleted},
	} {
		if err := b.store.CreateRun(run); err != nil {
			t.Fatal(err)
		}
	}
	e := b.withBook(nil)
	defer e.Close()
	var mu sync.Mutex
	var handed []string
	e.HandOff(func(_ context.Context, run store.Run) bool {
		mu.Lock()
		defer mu.Unlock()
		handed = append(handed, run.ID)
		return true
	})
	if err := e.ResumeLapsed(); err != nil {
		t.Fatal(err)
	}
	e.Wait()
	mu.Lock()
	defer mu.Unlock()
	if len(handed) != 1 || handed[0] != "run_sync" {
		t.Fatalf("want only the running sync run handed off, got %v", handed)
	}
	if run, _, _ := b.store.LoadRun("run_sync"); run.Status != store.RunRunning {
		t.Fatalf("the engine must leave a run it handed off alone, it is %s", run.Status)
	}
}
