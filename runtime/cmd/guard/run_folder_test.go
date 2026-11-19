package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/runfolder"
)

func TestAC11AC12TheGuardKeepsEachRunsIndexBesideTheStoreAsItsRecordSays(t *testing.T) {
	g := newWakeGuard(t, map[string]string{longAgent: longPlan}, routesOf(longRoute))
	w := &longWorker{runs: map[string]int{}, stopped: true}
	worker := httptest.NewServer(w.stub().Handler())
	t.Cleanup(worker.Close)
	g.options.worker = worker.URL
	s := g.serving()
	opened, e, api, err := start(context.Background(), &s)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	defer func() { _ = opened.Close() }()
	answer := apiPost(api.Handler(), "/api/runs", `{"agent":"`+longAgent+`"}`)
	var run struct {
		RunID string `json:"runId"`
	}
	if err := json.Unmarshal(answer.Body.Bytes(), &run); err != nil || run.RunID == "" {
		t.Fatalf("starting the run gave %d %s", answer.Code, answer.Body.String())
	}
	e.Wait()
	e.Close()
	written, err := os.ReadFile(filepath.Join("storage", "runs", run.RunID, "INDEX.md"))
	if err != nil {
		t.Fatalf("the run's index is missing: %v", err)
	}
	again := runfolder.NewInside()
	if err := (runfolder.Indexer{Folder: again, Runs: opened}).Moved(context.Background(), run.RunID); err != nil {
		t.Fatal(err)
	}
	want, _ := again.Get(context.Background(), run.RunID, "INDEX.md")
	if string(written) != string(want) || !strings.Contains(string(written), "# Run "+run.RunID+" of tally") ||
		!strings.Contains(string(written), "- running: 701 items, listed in [running/INDEX.md]") {
		t.Errorf("the index is\n%s\nwant\n%s", written, want)
	}
	if step, err := os.ReadFile(filepath.Join("storage", "runs", run.RunID, "running", "INDEX.md")); err != nil ||
		strings.Count(string(step), "\n- ") != longItems+1 {
		t.Errorf("the step index of the loop is %.200s (%v)", step, err)
	}
}
