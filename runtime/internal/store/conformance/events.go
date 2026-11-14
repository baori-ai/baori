package conformance

import (
	"reflect"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/suite"
)

func replay(t suite.T, h Harness) {
	t.Helper()
	t.Run("11 AC-1 events are numbered per run from one and replay in order from any seq", func(t suite.T) {
		eventsInOrder(t, fresh(t, h))
	})
	t.Run("12 AC-1 erase drops the content of a run and keeps its outline", func(t suite.T) {
		erased(t, fresh(t, h))
	})
}

func eventOf(kind string) store.Event {
	return store.Event{
		Type: kind, Timestamp: events.Stamp{Time: noon()}, RunID: "r1", StepName: "s", Input: map[string]any{"a": 1.0},
		Output: "said", Message: "hello",
	}
}

func eventsInOrder(t suite.T, s store.Store) {
	t.Helper()
	withRun(t, s, "r1")
	withRun(t, s, "r2")
	kinds := []string{events.TypeRunStarted, events.TypeStepStarted, events.TypeStepFinished}
	for i, kind := range kinds {
		seq, err := s.AppendEvent("r1", eventOf(kind))
		if err != nil || seq != i+1 {
			t.Fatalf("event %d got seq %d (%v)", i+1, seq, err)
		}
	}
	if seq, err := s.AppendEvent("r2", eventOf(events.TypeRunStarted)); err != nil || seq != 1 {
		t.Fatalf("the first event of another run got seq %d (%v)", seq, err)
	}
	for from, want := range map[int]int{0: 3, 1: 3, 2: 2, 3: 1, 4: 0} {
		got, err := s.Events("r1", from)
		if err != nil || len(got) != want {
			t.Fatalf("events from %d are %d (%v), want %d", from, len(got), err, want)
		}
		replayed(t, got, kinds[len(kinds)-want:], len(kinds)-want+1)
	}
}

func replayed(t suite.T, got []store.Event, kinds []string, first int) {
	t.Helper()
	for i, e := range got {
		wanted := eventOf(kinds[i])
		wanted.Seq = first + i
		if !reflect.DeepEqual(e, wanted) {
			t.Fatalf("event %d came back as %+v, want %+v", wanted.Seq, e, wanted)
		}
	}
}

func erased(t suite.T, s store.Store) {
	t.Helper()
	withRun(t, s, "r1")
	must(t, s.SaveStep("r1", "a", store.StepResult{Status: stepDone, Input: "in", Output: "out", Error: "e"}))
	if _, err := s.AppendEvent("r1", eventOf(events.TypeStepFinished)); err != nil {
		t.Fatalf("append: %v", err)
	}
	must(t, s.EraseContent("r1"))
	checkErased(t, s, "r1")
}

func checkErased(t suite.T, s store.Store, runID string) {
	t.Helper()
	run, steps, err := s.LoadRun(runID)
	must(t, err)
	if run.Input != nil || run.Result != nil || run.Agent != agentName {
		t.Fatalf("the erased run is %+v", run)
	}
	if len(steps) != 1 || !reflect.DeepEqual(steps[0], store.StepResult{Path: "a", Status: stepDone}) {
		t.Fatalf("the erased steps are %+v", steps)
	}
	stream, err := s.Events(runID, 0)
	must(t, err)
	if len(stream) != 1 || stream[0].Input != nil || stream[0].Message != "" || stream[0].Type == "" {
		t.Fatalf("the erased events are %+v", stream)
	}
}
