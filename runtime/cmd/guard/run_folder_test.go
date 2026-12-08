package main

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/runfolder"
	workerwire "github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

// indexAsTheRecordSays checks the run's INDEX.md on disk is the one its record builds, naming the loop's step index.
func indexAsTheRecordSays(t *testing.T, runs runfolder.Runs, runID string) {
	t.Helper()
	written, err := os.ReadFile(filepath.Clean(filepath.Join("storage", "runs", runID, "INDEX.md")))
	if err != nil {
		t.Fatalf("the run's index is missing: %v", err)
	}
	again := runfolder.NewInside()
	if err := (runfolder.Indexer{Folder: again, Runs: runs}).Moved(context.Background(), runID); err != nil {
		t.Fatal(err)
	}
	want, _ := again.Get(context.Background(), runID, "INDEX.md")
	if string(written) != string(want) || !strings.Contains(string(written), "# Run "+runID+" of tally") ||
		!strings.Contains(string(written), "- running: 701 items, listed in [running/INDEX.md]") {
		t.Errorf("the index is\n%s\nwant\n%s", written, want)
	}
}

func TestAC11AC12TheGuardKeepsEachRunsIndexBesideTheStoreAsItsRecordSays(t *testing.T) {
	g := newWakeGuard(t, map[string]string{longAgent: longPlan}, routesOf(longRoute))
	w := &longWorker{runs: map[string]int{}, stopped: true}
	worker := httptest.NewServer(w.stub().Handler())
	t.Cleanup(worker.Close)
	g.options.Worker = worker.URL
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
	indexAsTheRecordSays(t, opened, run.RunID)
	if step, err := os.ReadFile(filepath.Join("storage", "runs", run.RunID, "running", "INDEX.md")); err != nil ||
		strings.Count(string(step), "\n- ") != longItems+1 {
		t.Errorf("the step index of the loop is %.200s (%v)", step, err)
	}
}

const (
	leakyAgent = "leaky"
	leakyPlan  = `{"plan":1,"agent":"leaky","version":"1.0.0","input":{},"steps":[` +
		`{"id":"leak","kind":"code","step":"l"},` +
		`{"id":"each","kind":"each","reads":["leak.lines"],"steps":[{"id":"echo","kind":"code","step":"e"}]}]}`
	leakyRoute = `{"kind":"http","address":"/leaky","agent":"leaky","file":"entries/agents.ts",` +
		`"auth":{"kind":"api-key"},"public":false}`
	leakySecret = "sk-planted-0123456789"
)

// leakyLines is the field the leaky worker gives its loop's items in.
const leakyLines = "lines"

type (
	leakyIn  = workerwire.ExecuteRequest
	leakyOut = workerwire.ExecuteResponse
)

func leakyWorker() *workertest.Stub {
	stub := workertest.New()
	stub.On("leak", workertest.Script{Execute: func(context.Context, leakyIn) (leakyOut, error) {
		found := make([]any, 3)
		for i := range found {
			found[i] = map[string]any{"n": float64(i), "token": leakySecret}
		}
		body := strings.Repeat("x", runfolder.BigOutput) + leakySecret
		return leakyOut{Output: map[string]any{leakyLines: found, "body": body}}, nil
	}})
	stub.On("each.echo", workertest.Script{Execute: func(_ context.Context, req leakyIn) (leakyOut, error) {
		return leakyOut{Output: map[string]any{"echo": req.Context["item"]}}, nil
	}})
	return stub
}

// startLeaky starts a guard that read the planted secret through its reader and runs the leaky agent to its end.
func startLeaky(t *testing.T) (*engine.Engine, http.Handler, string) {
	t.Helper()
	g := newWakeGuard(t, map[string]string{leakyAgent: leakyPlan}, routesOf(leakyRoute))
	writeFile(t, "secrets/PLANTED_KEY", leakySecret)
	g.options.Secrets = "secrets"
	worker := httptest.NewServer(leakyWorker().Handler())
	t.Cleanup(worker.Close)
	g.options.Worker = worker.URL
	s := g.serving()
	opened, e, api, err := start(context.Background(), &s)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	t.Cleanup(func() { _ = opened.Close() })
	if got, err := s.secrets.Get("PLANTED_KEY"); got != leakySecret || err != nil {
		t.Fatalf("the secret read gave %q %v", got, err)
	}
	answer := apiPost(api.Handler(), "/api/runs", `{"agent":"`+leakyAgent+`"}`)
	var run struct {
		RunID string `json:"runId"`
	}
	if err := json.Unmarshal(answer.Body.Bytes(), &run); err != nil || run.RunID == "" {
		t.Fatalf("starting the run gave %d %s", answer.Code, answer.Body.String())
	}
	e.Wait()
	return e, api.Handler(), run.RunID
}

// filesHolding gives how many files the folder holds and the names of those holding the text.
func filesHolding(folder fs.FS, text string) (int, []string) {
	files, holding := 0, []string{}
	_ = fs.WalkDir(folder, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		files++
		if data, _ := fs.ReadFile(folder, path); strings.Contains(string(data), text) {
			holding = append(holding, path)
		}
		return nil
	})
	return files, holding
}

func TestAC11ASecretTheGuardReadIsInNoFileOfTheRunsFolderAndTheAgentKeepsItsNotes(t *testing.T) {
	e, api, runID := startLeaky(t)
	written := apiSend(api, http.MethodPut, "/api/runs/"+runID+"/notes", "key "+leakySecret)
	if written.Code != http.StatusNoContent {
		t.Fatalf("keeping the notes gave %d %s", written.Code, written.Body.String())
	}
	e.Close()
	folder := os.DirFS(filepath.Join("storage", "runs", runID))
	files, holding := filesHolding(folder, leakySecret)
	if len(holding) > 0 {
		t.Errorf("%v hold the secret", holding)
	}
	if _, err := fs.Stat(folder, "leak/leak.json.sealed"); err != nil || files < 4 {
		t.Errorf("the big output is not sealed in its step folder (%v), %d files", err, files)
	}
	notes, _ := fs.ReadFile(folder, runfolder.Notes)
	if string(notes) != "key "+runfolder.Withheld {
		t.Errorf("the notes are %q", notes)
	}
}

func TestAC11TheRunFoldersAreTheFlagsDirectoryOrKeptInTheProcessOnStoreMemory(t *testing.T) {
	flagged := runFolderOf(serving{options: serveOptions{RunFolders: "elsewhere", Store: storeMemory}}, nil, nil)
	if local, ok := flagged.Folder.(runfolder.Local); !ok || local.Root != "elsewhere" ||
		flagged.Sealer != nil || flagged.Secrets != nil {
		t.Errorf("--run-folders gave %#v", flagged)
	}
	if _, ok := runFolderOf(serving{options: serveOptions{Store: storeMemory}}, nil, nil).Folder.(*runfolder.Inside); !ok {
		t.Error("--store memory does not keep the run folders in the process")
	}
}
