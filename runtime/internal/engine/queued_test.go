package engine_test

import (
	"testing"
	"testing/synctest"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const parcelArrived = "parcel.arrived"

func TestTD01M6HPC6M2YEAC39AnEventBehindADrivenRunIsQueuedNotDeliveredUntilTheRunTakesIt(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		release := heldOpen(b, "g.slow")
		runID := b.start(planOf(t, parallelGroup(waitForParcel, slowLookup)), nil)
		synctest.Wait()
		var got engine.Delivered
		var err error
		within(t, "a delivery behind the drive", func() {
			got, err = b.engine.Deliver(engine.Delivery{Event: parcelArrived, Payload: map[string]any{}})
		})
		if err != nil || got.Taken != 0 || got.Queued != 1 {
			t.Fatalf("delivered %+v with %v, want it queued and not yet taken", got, err)
		}
		expect(t, "no wait ended while the drive holds the run", len(named(b.events(runID), events.NameWaitEnded)), 0)
		release()
		b.engine.Wait()
		expect(t, "wait ended once the run took it", len(named(b.events(runID), events.NameWaitEnded)), 1)
		expect(t, "run", b.status(runID), store.RunCompleted)
		again, err := b.engine.Deliver(engine.Delivery{Event: parcelArrived, Payload: map[string]any{}})
		if err != nil || again != (engine.Delivered{}) {
			t.Errorf("a second delivery gave %+v with %v, want nobody waiting", again, err)
		}
	})
}
