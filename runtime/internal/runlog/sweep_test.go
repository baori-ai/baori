package runlog

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
)

// @obligation AC-27 EF-16
// TestEF16AC27SweepDeletesAtSevenDaysAndOneSecond proves on an injected clock that a run at 7 days and one second is
// deleted by the sweep and no longer read, while one at 7 days less one second stays.
func TestEF16AC27SweepDeletesAtSevenDaysAndOneSecond(t *testing.T) {
	store, clock := newStore(t)
	w := writerFor(store, envProd)
	record(t, w, "old", start, Step{Step: "s", At: start})
	record(t, w, "young", start.Add(2*time.Second), Step{Step: "s", At: start.Add(2 * time.Second)})
	clock.set(start.Add(MaxAge + time.Second))
	if got := readAll(t, store, envProd); len(got.Runs) != 1 || got.Runs[0].RunID != "young" {
		t.Fatalf("got %+v, want only the young run read before the sweep", got.Runs)
	}
	Sweeper{Store: store, Clock: clock}.Every(context.Background(), func(err error) { t.Fatal(err) })
	stems, _ := store.list(envProd)
	if len(stems) != 1 {
		t.Fatalf("got %v, want the old run deleted and the young one kept", stems)
	}
	clock.set(start.Add(2*time.Second + MaxAge + time.Second))
	if deleted, err := store.Sweep(); deleted != 1 || err != nil {
		t.Fatalf("got %d, %v, want the young run deleted once it ages", deleted, err)
	}
	if deleted, err := (&Store{Dir: t.TempDir() + "/none", Now: clock.Now}).Sweep(); deleted != 0 || err != nil {
		t.Fatalf("got %d, %v, want a missing folder swept as empty", deleted, err)
	}
}

// fakeEvents is a run store of fixed events per run.
type fakeEvents struct {
	runs map[string][]events.Event
	err  error
}

func (f fakeEvents) Events(runID string, from int) ([]events.Event, error) {
	var out []events.Event
	for _, event := range f.runs[runID] {
		if event.Seq >= from {
			out = append(out, event)
		}
	}
	return out, f.err
}

func at(offset time.Duration) events.Stamp { return events.Stamp{Time: start.Add(offset)} }

// @obligation AC-27 EF-16
// TestEF16AC27RecorderWritesFinishedStepsToolResultsAndRunErrors proves the recorder the guard subscribes to the hub
// writes one log per run from its stored events, each read once, and ignores every other event.
func TestEF16AC27RecorderWritesFinishedStepsToolResultsAndRunErrors(t *testing.T) {
	store, _ := newStore(t)
	trace := &events.Trace{TraceID: traceA}
	stored := fakeEvents{runs: map[string][]events.Event{runOne: {
		{Seq: 1, Type: events.TypeRunStarted, Timestamp: at(0)},
		{Seq: 2, Type: events.TypeStepStarted, Timestamp: at(time.Second)},
		{
			Seq: 3, Type: events.TypeToolCallResult, Timestamp: at(2 * time.Second), Service: "crm", ToolCallName: "find",
			Content: `{"name":"ann"}`, Trace: trace,
		},
		{
			Seq: 4, Type: events.TypeStepFinished, Timestamp: at(3 * time.Second), Step: &events.StepRef{Path: "a.b"},
			Status: events.StatusFailed, Output: map[string]any{"ok": false}, Trace: trace,
		},
		{Seq: 5, Type: events.TypeRunError, Timestamp: at(4 * time.Second), Code: "model-down", Message: "down"},
	}}}
	recorder := NewRecorder(writerFor(store, TestEnvironment), stored, nil)
	recorder.Notified(runOne)
	recorder.Drain()
	recorder.Notified(runOne)
	recorder.Drain()
	got := readAll(t, store, TestEnvironment)
	shapedLog(t, got)
	steps := got.Runs[0].Steps
	if len(steps) != 3 || string(got.Runs[0].StartedAt) != "2026-12-01T12:00:00Z" {
		t.Fatalf("got %+v, want three steps once each", got.Runs)
	}
	if steps[0].Step != "crm:find" || steps[0].TraceID != traceA || steps[0].Answer.Text != `{"name":"ann"}` ||
		steps[1].Step != "a.b" || steps[1].Code != "failed" || steps[2].Step != "run" || steps[2].Code != "model-down" {
		t.Fatalf("got %+v", steps)
	}

	broken := NewRecorder(writerFor(store, TestEnvironment), fakeEvents{err: errors.New("gone")}, nil)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { broken.Run(ctx); close(done) }()
	broken.Notified("run-2")
	cancel()
	<-done
}
