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

// Proves AC-31.
func TestAC31TheHubKeepsEachTextWakesItsReadersAndHandsItToEveryTap(t *testing.T) {
	hub := events.NewHub()
	woken, cancel := hub.Subscribe("run")
	defer cancel()
	var tapped []string
	hub.Tap(func(runID string, event events.Event) {
		piece, _ := event.Value[events.KeyText].(string)
		tapped = append(tapped, runID+":"+piece)
	})
	hub.Text("run", text("a", "a-1", "Hel"))
	select {
	case <-woken:
	default:
		t.Fatal("a reader of the run was not woken by its text")
	}
	if len(tapped) != 1 || tapped[0] != "run:Hel" {
		t.Errorf("tapped %v, want the one text", tapped)
	}
	if found, next := hub.Live().Since("run", 0); len(found) != 1 || next != 1 {
		t.Errorf("the hub holds %d frames up to %d, want 1 up to 1", len(found), next)
	}
}

// Proves AC-31.
func TestAC31AReaderPastTheFramesHeldIsGivenOnlyTheNewOnes(t *testing.T) {
	live := events.NewLive()
	live.Add("run", text("a", "a-1", "one"))
	live.Add("run", text("a", "a-1", "two"))
	found, next := live.Since("run", 1)
	if len(found) != 1 || found[0].Value[events.KeyText] != "two" || next != 2 {
		t.Fatalf("from place 1 found %v up to %d, want two up to 2", found, next)
	}
}

// Proves AC-31.
func TestAC31ARunWithNoStreamedTextHoldsNothingAndKeepsTheReadersPlace(t *testing.T) {
	live := events.NewLive()
	live.Clear("none", "a")
	if found, next := live.Since("none", 3); found != nil || next != 3 {
		t.Errorf("an unknown run gave %v up to %d, want nothing at 3", found, next)
	}
	if caught, next := live.CatchUp("none"); caught != nil || next != 0 {
		t.Errorf("an unknown run caught up %v to %d, want nothing at 0", caught, next)
	}
}

// Proves AC-31.
func TestAC31TextReadBackFromJSONOrHeldByValueIsPlacedUnderItsStep(t *testing.T) {
	live := events.NewLive()
	byValue := text("a", "a-1", "one ")
	byValue.Value["step"] = events.StepRef{ID: "a", Path: "a"}
	fromJSON := text("a", "a-1", "two")
	fromJSON.Value["step"] = map[string]any{"id": "a", "path": "a"}
	var none *events.StepRef
	unplaced := text("", "x-1", "lost")
	unplaced.Value["step"] = none
	live.Add("run", byValue)
	live.Add("run", fromJSON)
	live.Add("run", unplaced)
	live.Clear("run", "")
	caught, _ := live.CatchUp("run")
	if len(caught) != 1 || caught[0].Value[events.KeyText] != "one two" {
		t.Fatalf("caught %v, want step a's joined text alone", caught)
	}
}
