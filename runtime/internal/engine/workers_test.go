package engine_test

import (
	"slices"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

func TestANewWorkerBecomesCurrentAndTheOldOneStaysListed(t *testing.T) {
	workers := engine.NewWorkers("old", workertest.New())
	if workers.Current() != 0 {
		t.Fatalf("got %d, want generation zero", workers.Current())
	}
	if got := workers.Add("new", workertest.New()); got != 1 {
		t.Errorf("got %d, want generation one", got)
	}
	if workers.Current() != 1 {
		t.Errorf("got %d, want the new one current", workers.Current())
	}
}

func TestRunningWaitingAndParkedRunsHoldTheirWorkerAndFinishedOnesDoNot(t *testing.T) {
	memoryStore := memory.New()
	first := workertest.New()
	workers := engine.NewWorkers("old", first)
	e := engine.New(engine.Options{Store: memoryStore, Workers: workers})
	t.Cleanup(e.Close)
	e.AddWorker("new", workertest.New())
	statuses := []string{
		store.RunRunning, store.RunWaiting, store.RunParked, store.RunCompleted, store.RunStopped, store.RunFailed,
	}
	for _, status := range statuses {
		run := store.Run{ID: "run_" + status, Agent: "a", Status: status, Created: time.UnixMilli(1), Plan: []byte(`{}`)}
		if err := memoryStore.CreateRun(run); err != nil {
			t.Fatalf("creating: %v", err)
		}
	}
	listed, err := e.Workers()
	if err != nil {
		t.Fatalf("listing: %v", err)
	}
	want := []engine.WorkerStatus{{Address: "old", LiveRuns: 3}, {Address: "new", Current: true}}
	if !slices.Equal(listed, want) {
		t.Errorf("got %+v, want %+v", listed, want)
	}
}

func TestOneWorkerOptionsKeepWorking(t *testing.T) {
	e := engine.New(engine.Options{Store: memory.New(), Worker: workertest.New()})
	t.Cleanup(e.Close)
	listed, err := e.Workers()
	if err != nil {
		t.Fatalf("listing: %v", err)
	}
	if len(listed) != 1 || !listed[0].Current {
		t.Errorf("got %+v, want one current worker", listed)
	}
}
