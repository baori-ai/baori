package runlock_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/runlock"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

func TestAC1103AStoppingEngineWritesNothingMoreToItsRuns(t *testing.T) {
	var stopping atomic.Bool
	held := runlock.Stopping(memory.New(), &stopping)
	now := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	run := store.Run{ID: "r1", Agent: "a", Status: store.RunRunning, Created: now}
	if err := held.CreateRun(run); err != nil {
		t.Fatal(err)
	}
	if err := held.UpdateRun(run); err != nil {
		t.Fatalf("a write before the stop was refused: %v", err)
	}
	stopping.Store(true)
	for name, err := range map[string]error{
		"step":      held.SaveStep("r1", "s1", store.StepResult{Path: "s1"}),
		"run":       held.UpdateRun(run),
		"operation": held.CreateOperation(store.Operation{ID: "op_1", RunID: "r1"}),
		"settling":  held.UpdateOperation("op_1", store.Outcome{}),
	} {
		if !errors.Is(err, runlock.ErrStopping) {
			t.Errorf("the %s write after the stop gave %v", name, err)
		}
	}
	if _, err := held.AppendEvent("r1", store.Event{}); !errors.Is(err, runlock.ErrStopping) {
		t.Errorf("an event after the stop gave %v", err)
	}
}

func TestAC1103OnlyADriveCutOffByTheStopIsLeftRunning(t *testing.T) {
	var stopping atomic.Bool
	var logged bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logged, nil))
	ended, cancel := context.WithCancel(context.Background())
	cancel()
	if runlock.Stopped(ended, &stopping, logger, "r1") {
		t.Error("a run cancelled on its own was taken for a stop of the engine")
	}
	stopping.Store(true)
	if runlock.Stopped(context.Background(), &stopping, logger, "r1") {
		t.Error("a drive still going was taken for cut off")
	}
	if !runlock.Stopped(ended, &stopping, logger, "r1") || !strings.Contains(logged.String(), "runId=r1") {
		t.Errorf("a drive the stop cut off was not left running: %q", logged.String())
	}
}

func TestAC1101TheLapsedSweepTakesATurnOnceAThirdOfTheLeaseTerm(t *testing.T) {
	var stopping atomic.Bool
	start := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	pace := runlock.NewPace(start, &stopping)
	if pace.Due(start.Add(runlock.Term/3 - time.Second)) {
		t.Error("a turn came before a third of the term")
	}
	turn := start.Add(runlock.Term / 3)
	if !pace.Due(turn) || pace.Due(turn) {
		t.Error("the turn a third of the term on was not given exactly once")
	}
	stopping.Store(true)
	if pace.Due(turn.Add(runlock.Term)) {
		t.Error("a stopping engine took a turn")
	}
	var none *runlock.Pace
	if none.Due(turn) {
		t.Error("a nil pace took a turn")
	}
}
