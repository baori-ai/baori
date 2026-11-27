package framewire

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/runlog"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

// runLogRun is the run the run log tests record.
const runLogRun = "run-1"

// @obligation AC-27 EF-16
// TestEF16AC27TheGuardWritesARunLogFromTheHubWhenTheFolderIsSet proves a guard with BAORI_RUN_LOG_DIR subscribes the
// run log writer to the hub: a run's finished step is written under the folder for this environment, cleaned of the
// secrets the guard holds.
func TestEF16AC27TheGuardWritesARunLogFromTheHubWhenTheFolderIsSet(t *testing.T) {
	dir := t.TempDir()
	held, hub := memory.New(), events.NewHub()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	in := Inputs{
		Env: settings{RunLogDir: dir, PeersEnvironment: runlog.TestEnvironment}.env,
		Now: at, Store: held, Hub: hub, Context: ctx, Secrets: func() []string { return []string{"s3cr3t-value"} },
	}
	if _, err := Build(in); err != nil {
		t.Fatal(err)
	}
	if err := held.CreateRun(store.Run{ID: runLogRun, Agent: "a"}); err != nil {
		t.Fatal(err)
	}
	for _, event := range []events.Event{
		{Type: events.TypeRunStarted, Timestamp: events.Stamp{Time: at()}},
		{
			Type: events.TypeStepFinished, Timestamp: events.Stamp{Time: at()}, StepName: "lookup",
			Status: events.StatusDone, Output: "found s3cr3t-value",
		},
	} {
		if _, err := held.AppendEvent(runLogRun, event); err != nil {
			t.Fatal(err)
		}
	}
	hub.Notify(runLogRun)
	waitForRunLog(t, dir)
}

// waitForRunLog waits for the recorder to write the run's file and checks it holds the step without the secret.
func waitForRunLog(t *testing.T, dir string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		files, _ := filepath.Glob(filepath.Join(dir, runlog.TestEnvironment, "*_"+runLogRun+".json"))
		if len(files) == 1 {
			raw, _ := os.ReadFile(files[0])
			if strings.Contains(string(raw), "s3cr3t-value") || !strings.Contains(string(raw), "lookup") {
				t.Fatalf("got %s, want the step with the secret withheld", raw)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the run log was not written")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// @obligation AC-27 EF-16
// TestEF16AC27TheRunLogNeedsTheEnvironmentAndIsOffWhenUnset proves an unset folder writes nothing and a folder
// without BAORI_ENVIRONMENT stops the guard with the settings it needs.
func TestEF16AC27TheRunLogNeedsTheEnvironmentAndIsOffWhenUnset(t *testing.T) {
	if err := runLogOf(inputs(t, settings{})); err != nil {
		t.Fatalf("got %v, want an unset folder to write nothing", err)
	}
	err := runLogOf(inputs(t, settings{RunLogDir: t.TempDir()}))
	if err == nil || !strings.Contains(err.Error(), PeersEnvironment) {
		t.Fatalf("got %v, want BAORI_ENVIRONMENT asked for", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := (sleeper{now: at}).Sleep(ctx, time.Hour); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want the sleep ended by the context", err)
	}
	clock := sleeper{now: at}
	if err := clock.Sleep(context.Background(), time.Millisecond); err != nil || !clock.Now().Equal(at()) {
		t.Fatalf("got %v, want a short sleep to end on its own", err)
	}
}
