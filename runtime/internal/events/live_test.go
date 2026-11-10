package events_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
)

func text(path, attempt, piece string) events.Event {
	return events.Event{Type: events.TypeCustom, Name: events.NameModelText, Value: map[string]any{
		"step":              &events.StepRef{ID: path, Path: path},
		events.KeyAttemptID: attempt, events.KeyText: piece,
	}}
}

// Proves AC-31.
func TestAC31ClearForgetsTheStreamedTextOfAFinishedStep(t *testing.T) {
	live := events.NewLive()
	live.Add("run", text("a", "a-1", "Hel"))
	live.Add("run", text("a", "a-1", "lo"))
	live.Add("run", text("b", "b-1", "Hi"))
	live.Clear("run", "a")
	caught, _ := live.CatchUp("run")
	if len(caught) != 1 || caught[0].Value[events.KeyText] != "Hi" {
		t.Fatalf("after clearing a, caught %v, want only b's text", caught)
	}
	if found, _ := live.Since("run", 0); len(found) != 1 {
		t.Errorf("after clearing a, %d frames held, want 1", len(found))
	}
}

// Proves AC-31.
func TestAC31AReaderJoiningTwoParallelStreamsCatchesUpOnBoth(t *testing.T) {
	live := events.NewLive()
	live.Add("run", text("a", "a-1", "one "))
	live.Add("run", text("b", "b-1", "two "))
	live.Add("run", text("a", "a-1", "three"))
	live.Add("run", text("b", "b-1", "four"))
	caught, next := live.CatchUp("run")
	if next != 4 {
		t.Errorf("next place %d, want 4", next)
	}
	if len(caught) != 2 {
		t.Fatalf("caught %d steps, want 2: %v", len(caught), caught)
	}
	if caught[0].Value[events.KeyText] != "one three" || caught[1].Value[events.KeyText] != "two four" {
		t.Errorf("caught %q and %q, want each step's own text",
			caught[0].Value[events.KeyText], caught[1].Value[events.KeyText])
	}
}
