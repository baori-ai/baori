package claims

import (
	"errors"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/suite"
)

// heldPath is a path early answers are held under in these checks.
const heldPath = "~event/paid"

func held(at int, payload any) store.TicketAnswer {
	later := time.Duration(at) * time.Second
	return store.TicketAnswer{RunID: runOne, Path: heldPath, Payload: payload, At: start().Add(later)}
}

// heldCap holds most distinct early answers under one path, counts a repeat as none, and refuses one more.
func heldCap(t suite.T, h Harness) {
	one, two := pair(t, h)
	for at := range 3 {
		if took, err := one.HoldAnswer(held(at, map[string]any{"n": float64(at)}), 3); err != nil || !took {
			t.Fatalf("early answer %d was not held: %v %v", at, took, err)
		}
	}
	if took, err := two.HoldAnswer(held(9, map[string]any{"n": float64(1)}), 3); err != nil || took {
		t.Errorf("a repeat of a held answer was held again or refused: %v %v", took, err)
	}
	if _, err := two.HoldAnswer(held(10, map[string]any{"n": float64(7)}), 3); !errors.Is(err, store.ErrHeldFull) {
		t.Errorf("a distinct answer over the cap was not refused as full: %v", err)
	}
	listed, err := one.TicketAnswers(runOne)
	if err != nil || len(listed) != 3 || listed[2].Attempt != 3 {
		t.Errorf("the held answers: %+v %v", listed, err)
	}
}

// heldTaken marks a held answer delivered when the step that took it saves its result, and frees its place.
func heldTaken(t suite.T, h Harness) {
	one, two := pair(t, h)
	if err := one.CreateRun(store.Run{ID: runOne, Status: store.RunRunning}); err != nil {
		t.Fatalf("creating a run: %v", err)
	}
	_, _ = one.HoldAnswer(held(0, "a"), 1)
	took := &store.Took{Path: heldPath, Attempt: 1}
	done := store.StepResult{Status: events.StatusDone, Attempt: 1, Took: took}
	if err := two.SaveStep(runOne, "wait", done); err != nil {
		t.Fatalf("saving the step that took it: %v", err)
	}
	listed, _ := one.TicketAnswers(runOne)
	if len(listed) != 1 || !listed[0].Delivered {
		t.Errorf("the taken answer was not marked delivered in the step's write: %+v", listed)
	}
	if again, err := one.HoldAnswer(held(1, "b"), 1); err != nil || !again {
		t.Errorf("a delivered answer still counted against the cap: %v %v", again, err)
	}
}

// heldForgotten deletes the held answers of an ended run in batches, oldest first, and keeps those of a live run.
func heldForgotten(t suite.T, h Harness) {
	one, two := pair(t, h)
	for _, run := range []store.Run{{ID: runOne, Status: store.RunCompleted}, {ID: runTwo, Status: store.RunWaiting}} {
		if err := one.CreateRun(run); err != nil {
			t.Fatalf("creating a run: %v", err)
		}
	}
	for at := range 3 {
		_, _ = one.HoldAnswer(held(at, float64(at)), 8)
	}
	live := held(0, "x")
	live.RunID = runTwo
	_, _ = one.HoldAnswer(live, 8)
	_, _, _ = one.SaveTicketAnswer(store.TicketAnswer{RunID: runOne, Path: verifyPath, Attempt: 1, At: start()})
	first, err := two.ForgetHeld("~event/", 2)
	second, _ := two.ForgetHeld("~event/", 2)
	kept, _ := one.TicketAnswers(runOne)
	others, _ := one.TicketAnswers(runTwo)
	if err != nil || first != 2 || second != 1 || len(kept) != 1 || kept[0].Path != verifyPath || len(others) != 1 {
		t.Errorf("forgot %d then %d (%v), kept %+v and %+v", first, second, err, kept, others)
	}
}
