package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	workerwire "github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	longAgent = "tally"
	longItems = 700
	longStop  = "s0600"
	longPlan  = `{"plan":1,"agent":"tally","version":"1.0.0","input":{},"steps":[` +
		`{"id":"gather","kind":"code","step":"g"},` +
		`{"id":"running","kind":"reduce","reads":["gather.lines"],"start":{"total":0},` +
		`"steps":[{"id":"add","kind":"code","step":"a"}]}]}`
	longRoute = `{"kind":"http","address":"/tally","agent":"tally","file":"entries/agents.ts",` +
		`"auth":{"kind":"api-key"},"public":false}`
)

// longWorker is the worker of a long reduce: it counts each item's runs, and the first time it reaches the stop item it
// tells the test and blocks until the test lets it go, as a guard process that dies there never comes back.
type longWorker struct {
	mu      sync.Mutex
	runs    map[string]int
	reached chan struct{}
	hold    chan struct{}
	stopped bool
}

func (w *longWorker) stub() *workertest.Stub {
	stub := workertest.New()
	gather := func(context.Context, workerwire.ExecuteRequest) (workerwire.ExecuteResponse, error) {
		found := make([]any, longItems)
		for i := range found {
			found[i] = map[string]any{"sku": fmt.Sprintf("s%04d", i), "n": float64(i + 1)}
		}
		return workerwire.ExecuteResponse{Output: map[string]any{"lines": found}}, nil
	}
	stub.On("gather", workertest.Script{Execute: gather})
	stub.On("running.add", workertest.Script{Execute: w.add})
	return stub
}

func (w *longWorker) add(ctx context.Context, req workerwire.ExecuteRequest) (workerwire.ExecuteResponse, error) {
	item, _ := req.Context["item"].(map[string]any)
	sku, _ := item["sku"].(string)
	w.mu.Lock()
	first := sku == longStop && !w.stopped
	w.stopped = w.stopped || first
	w.mu.Unlock()
	if first {
		close(w.reached)
		select {
		case <-w.hold:
		case <-ctx.Done():
		}
		return workerwire.ExecuteResponse{}, &workerwire.CallError{Message: "the process died"}
	}
	w.mu.Lock()
	w.runs[sku]++
	w.mu.Unlock()
	carried, _ := req.Context["carried"].(map[string]any)
	total, _ := carried["total"].(float64)
	return workerwire.ExecuteResponse{Output: map[string]any{"total": total + item["n"].(float64)}}, nil
}

// dyingGuard serves the project, starts the long run and kills the guard at the stop item: the store is closed under
// the run before the worker answers, so nothing after the last checkpoint is kept.
func dyingGuard(t *testing.T, g *wakeGuard, agent string, reached, hold chan struct{}) string {
	t.Helper()
	s := g.serving()
	opened, e, api, err := start(context.Background(), &s)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	answer := apiPost(api.Handler(), "/api/runs", `{"agent":"`+agent+`"}`)
	var run struct {
		RunID string `json:"runId"`
	}
	if err := json.Unmarshal(answer.Body.Bytes(), &run); err != nil || run.RunID == "" {
		t.Fatalf("starting the long run gave %d %s", answer.Code, answer.Body.String())
	}
	select {
	case <-reached:
	case <-time.After(reachWithin):
		t.Fatal("the long run never reached the stop item")
	}
	_ = opened.Close()
	close(hold)
	e.Close()
	return run.RunID
}

// reachWithin bounds the wait for the long run to reach its stop item. Under the race detector, with every package
// of the Docker proofs running at once, the run alone takes about 15 seconds of CPU, so the bound only catches a hang.
const reachWithin = 2 * time.Minute

func TestAC4AC1ATwoDayLoopOnTheEmbeddedFileContinuesFromItsLastCheckpointAfterTheGuardIsKilled(t *testing.T) {
	g := newWakeGuard(t, map[string]string{longAgent: longPlan}, routesOf(longRoute))
	w := &longWorker{runs: map[string]int{}, reached: make(chan struct{}), hold: make(chan struct{})}
	worker := httptest.NewServer(w.stub().Handler())
	t.Cleanup(worker.Close)
	g.options.Worker = worker.URL
	runID := dyingGuard(t, g, longAgent, w.reached, w.hold)
	g.clock.Set(slotAt(9).Add(48 * time.Hour))
	again := restartedGuard(t, g)
	ranOnceBeforeTheCheckpoint(t, w)
	continuedToTheEnd(t, again, runID)
}

// restartedGuard starts the guard again on the same store, as a fresh process does, and waits for the runs it
// resumed.
func restartedGuard(t *testing.T, g *wakeGuard) kept {
	t.Helper()
	s := g.serving()
	again, e, api, err := start(context.Background(), &s)
	if err != nil {
		t.Fatalf("restart: %v", err)
	}
	t.Cleanup(func() { _ = again.Close() })
	defer e.Close()
	if err := startSlowTools(s, e, api); err != nil {
		t.Fatal(err)
	}
	e.Wait()
	return again
}

func ranOnceBeforeTheCheckpoint(t *testing.T, w *longWorker) {
	t.Helper()
	w.mu.Lock()
	defer w.mu.Unlock()
	for i := range 500 {
		if n := w.runs[fmt.Sprintf("s%04d", i)]; n != 1 {
			t.Errorf("item %d before the checkpoint ran %d times", i, n)
		}
	}
	for i := 500; i < longItems; i++ {
		if n := w.runs[fmt.Sprintf("s%04d", i)]; n < 1 || n > 2 {
			t.Errorf("item %d after the checkpoint ran %d times, want once or, in the lost batch, twice", i, n)
		}
	}
}

func continuedToTheEnd(t *testing.T, again kept, runID string) {
	t.Helper()
	run, _, err := again.LoadRun(runID)
	if err != nil || run.Status != store.RunCompleted {
		t.Fatalf("after the restart the run is %+v (%v)", run, err)
	}
	step, _ := again.Step(runID, "running")
	output, _ := step.Output.(map[string]any)
	total := output["total"]
	if want := float64(longItems * (longItems + 1) / 2); total != want {
		t.Errorf("the carried total is %v, want %v as an uninterrupted run gives", total, want)
	}
	stream, _ := again.Events(runID, 0)
	var counts []any
	for _, event := range stream {
		if event.Name == events.NameLoopCheckpoint {
			counts = append(counts, event.Value["count"])
		}
	}
	if fmt.Sprint(counts) != "[500 500 700]" && fmt.Sprint(counts) != "[500 700]" {
		t.Errorf("checkpoints at %v", counts)
	}
}
