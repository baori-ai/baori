package waitdue_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/earlyevent"
	"github.com/baori-ai/baori/runtime/internal/engine/waitdue"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

func settledStep() store.StepResult {
	settled := parked()
	settled.Status = events.StatusDone
	return settled
}

func TestAnEventNoStepWaitsForIsHeldEarly(t *testing.T) {
	b := newBench()
	d := earlyevent.Delivery{Event: paid, RunID: runA, Payload: map[string]any{"n": 1}}
	if err := b.deadlines(noon()).NotAwaited(b.run, d); err != nil {
		t.Fatal(err)
	}
	held, err := b.held.TicketAnswers(runA)
	if err != nil || len(held) != 1 || len(b.given) != 0 {
		t.Errorf("held %d events (%v) and gave %d", len(held), err, len(b.given))
	}
}

func TestAnEventHeldAsItsStepParkedIsGivenToItAtOnce(t *testing.T) {
	b := newBench(parked())
	d := earlyevent.Delivery{Event: paid, RunID: runA, Source: "shop", Payload: map[string]any{"n": 1}}
	if err := b.deadlines(noon()).NotAwaited(b.run, d); err != nil {
		t.Fatal(err)
	}
	if len(b.given) != 1 || b.given[0].Took == nil || b.given[0].Source != "shop" || len(b.resumed) != 1 {
		t.Errorf("gave %+v and resumed %v", b.given, b.resumed)
	}
	if len(b.failed) != 1 || b.failed[0] != nil {
		t.Errorf("giving the held event failed: %v", b.failed)
	}
}

func TestAnEventForAStepThatEndedIsNotHeld(t *testing.T) {
	b := newBench(settledStep())
	d := earlyevent.Delivery{Event: paid, RunID: runA}
	if err := b.deadlines(noon()).NotAwaited(b.run, d); !errors.Is(err, waitdue.ErrSettled) {
		t.Errorf("the event gave %v", err)
	}
	if held, _ := b.held.TicketAnswers(runA); len(held) != 0 {
		t.Errorf("held %d events", len(held))
	}
}

func TestAnEventForARunThatEndedIsRefusedOnlyWhenItsStepEnded(t *testing.T) {
	d := earlyevent.Delivery{Event: paid, RunID: runA}
	ended := newBench(settledStep())
	ended.run.run.Status = store.RunCompleted
	if err := ended.deadlines(noon()).LateForEnded(d); !errors.Is(err, waitdue.ErrSettled) {
		t.Errorf("an event for an ended run gave %v", err)
	}
	going := newBench(settledStep())
	gone := newBench()
	gone.openErr = fmt.Errorf("loading: %w", store.ErrNotFound)
	for name, b := range map[string]*bench{"a run still going": going, "a gone run": gone} {
		if err := b.deadlines(noon()).LateForEnded(d); err != nil {
			t.Errorf("%s gave %v", name, err)
		}
	}
	if err := ended.deadlines(noon()).LateForEnded(earlyevent.Delivery{Event: paid}); err != nil {
		t.Errorf("a broadcast gave %v", err)
	}
	broken := newBench()
	broken.openErr = errors.New("the store is down")
	if err := broken.deadlines(noon()).LateForEnded(d); err == nil {
		t.Error("a run that could not be loaded was not reported")
	}
}
