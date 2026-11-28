package engine_test

import (
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// @obligation AC-30
// @obligation LW-10
// OQ12 keeps waitFor deadlines open until the compiler emits waitFor, so a parked waitFor carries no deadline, no
// sweep ends it, and only a matching event resumes it.
func TestAC30AWaitForStepParksWithNoDeadlineAndNoSweepEndsIt(t *testing.T) {
	inBubble(t, func(b *bench) {
		runID := b.runToRest(planOf(b.t, waitFor, afterStep), nil)
		expect(t, "status once parked", b.status(runID), store.RunWaiting)
		expect(t, "the run has no deadline", b.run(runID).Deadline.IsZero(), true)
		pass(30 * 24 * time.Hour)
		expireNow(b.t, b.engine)
		expect(t, "status after a month and a sweep", b.status(runID), store.RunWaiting)
		delivered, err := b.engine.Deliver(engine.Delivery{Event: eventNam, Payload: map[string]any{textKey: "late"}})
		b.engine.Wait()
		if err != nil || delivered.Taken != 1 {
			t.Fatalf("got %+v, %v, want the late event taken", delivered, err)
		}
		expect(t, "status after the event", b.status(runID), store.RunCompleted)
	})
}
