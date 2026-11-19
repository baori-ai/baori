package engine_test

import (
	"errors"
	"fmt"
	"testing"
	"testing/synctest"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const waitOther = `{"id":"first","kind":"waitFor","event":"shipped","within":"2d","otherwise":{"action":"stop"}}`

func TestAC22AnEventAddressedToARunBeforeItsStepParksIsTakenOnceWhenItParks(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		runID := b.start(planOf(t, waitOne, waitFor, afterStep), nil)
		synctest.Wait()
		payload := map[string]any{textKey: "early"}
		early, err := b.engine.Deliver(engine.Delivery{Event: eventNam, RunID: runID, Payload: payload})
		if err != nil || early.Taken != 0 || b.status(runID) != store.RunRunning {
			t.Fatalf("the early event: %+v %v, status %s", early, err, b.status(runID))
		}
		if _, err := b.engine.Deliver(engine.Delivery{Event: eventNam, RunID: runID, Payload: payload}); err != nil {
			t.Fatalf("a repeat of the early event was refused: %v", err)
		}
		b.engine.Wait()
		output, _ := b.stepResult(runID, "reply").Output.(map[string]any)
		if b.status(runID) != store.RunCompleted || output[textKey] != "early" {
			t.Fatalf("the parked step did not take the held event: %s %v", b.status(runID), output)
		}
		held, _ := b.store.TicketAnswers(runID)
		if len(held) != 1 || !held[0].Delivered {
			t.Errorf("the held event was not kept once and marked delivered: %+v", held)
		}
		b.expectValidStream(runID)
	})
}

func TestAC22ABroadcastEventWithNoStepWaitingIsNotHeld(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		runID := b.start(planOf(t, waitOne, waitFor), nil)
		synctest.Wait()
		if _, err := b.engine.Deliver(engine.Delivery{Event: eventNam, Payload: map[string]any{}}); err != nil {
			t.Fatalf("a broadcast event: %v", err)
		}
		b.engine.Wait()
		held, _ := b.store.TicketAnswers(runID)
		if b.status(runID) != store.RunWaiting || len(held) != 0 {
			t.Errorf("a broadcast was held: %s %+v", b.status(runID), held)
		}
	})
}

func TestAC24ANinthDistinctEarlyEventIsRefusedRetryLaterAndARepeatIsNotCounted(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		runID := b.runToRest(planOf(t, waitOther, waitFor, afterStep), nil)
		send := func(n int) error {
			payload := map[string]any{textKey: fmt.Sprint(n)}
			_, err := b.engine.Deliver(engine.Delivery{Event: eventNam, Source: "crm", RunID: runID, Payload: payload})
			return err
		}
		for n := range 8 {
			if err := send(n); err != nil {
				t.Fatalf("early event %d: %v", n, err)
			}
		}
		if err := send(3); err != nil {
			t.Errorf("a repeat of a held event counted: %v", err)
		}
		if err := send(8); !errors.Is(err, store.ErrHeldFull) {
			t.Errorf("a ninth distinct event: got %v, want refused to retry later", err)
		}
		if _, err := b.engine.Deliver(engine.Delivery{Event: "shipped", RunID: runID}); err != nil {
			t.Fatalf("delivering the first wait's event: %v", err)
		}
		b.engine.Wait()
		output, _ := b.stepResult(runID, "reply").Output.(map[string]any)
		if b.status(runID) != store.RunCompleted || output[textKey] != "0" {
			t.Errorf("the step did not take the oldest held event: %s %v", b.status(runID), output)
		}
	})
}
