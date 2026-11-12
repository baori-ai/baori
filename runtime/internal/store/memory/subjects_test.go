package memory_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

const (
	subject  = "customer:digest"
	tagged   = "run_tagged"
	personal = "ann@example.com"
	finished = "finished"
)

func TestMemoryRule13ARunIsTaggedOnceAndListedAboutItsSubject(t *testing.T) {
	m := withRun(t, tagged)
	for range 2 {
		if err := m.TagSubject(tagged, subject); err != nil {
			t.Fatal(err)
		}
	}
	if err := m.TagSubject("run_9", subject); err == nil {
		t.Fatal("an unknown run was tagged")
	}
	runs, err := m.RunsAbout(subject)
	if err != nil || len(runs) != 1 || runs[0].ID != tagged {
		t.Fatalf("got %v %v", runs, err)
	}
	if none, _ := m.RunsAbout("customer:other"); len(none) != 0 {
		t.Fatalf("another subject lists %v", none)
	}
}

func withContent(t *testing.T) *memory.Store {
	t.Helper()
	m := withRun(t, tagged)
	saved := store.StepResult{Path: "draft", Status: finished, Input: personal, Output: personal}
	if err := m.SaveStep(tagged, "draft", saved); err != nil {
		t.Fatal(err)
	}
	started := events.Event{Type: events.TypeRunStarted, Input: personal, Message: personal}
	if _, err := m.AppendEvent(tagged, started); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestMemoryRule13EraseContentEmptiesTheRunItsStepsAndEventsAndKeepsTheOutline(t *testing.T) {
	m := withContent(t)
	if err := m.EraseContent(tagged); err != nil {
		t.Fatal(err)
	}
	run, steps, _ := m.LoadRun(tagged)
	found, _ := m.Events(tagged, 0)
	kept := len(steps) == 1 && steps[0].Status == finished && len(found) == 1
	if run.ID != tagged || !kept || steps[0].Input != nil || found[0].Input != nil || found[0].Message != "" {
		t.Fatalf("got %+v %+v %+v", run, steps, found)
	}
	if err := m.EraseContent("run_9"); err == nil {
		t.Fatal("an unknown run was erased")
	}
}
