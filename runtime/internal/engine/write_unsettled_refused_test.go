package engine_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// noNewOperation is a store that cannot record an attempt of a write.
type noNewOperation struct{ store.Store }

func (noNewOperation) CreateOperation(store.Operation) error { return errBroken }

// lostAt runs the steps in a guard process that dies as the answer of its write comes back.
func (b *bench) lostAt(steps ...string) string {
	b.t.Helper()
	dying := b.process(&lostAnswer{dyingStore{Store: b.store}}, nil)
	defer dying.Close()
	runID, err := dying.Start(engine.StartRequest{Plan: planOf(b.t, steps...)})
	if err != nil {
		b.t.Fatal(err)
	}
	dying.Wait()
	expect(b.t, "status after the crash", b.status(runID), store.RunRunning)
	return runID
}

// expectSentOnceAndParked holds that a write sent before the crash went out once and now waits for a person.
func expectSentOnceAndParked(b *bench, runID, path string) {
	b.t.Helper()
	expect(b.t, "sends", b.sends(path), 1)
	expect(b.t, "status", b.status(runID), store.RunParked)
	expectOpen(b, runID, store.OpUnknown)
}

// A write that went out before the crash and is refused when the run comes back is not a failed write: nobody knows
// what became of it, so the run parks for a person.
//
// @obligation AC-31
func TestAC31ASentWriteWhoseNextAttemptCannotBeRecordedParksItsRun(t *testing.T) {
	inBubble(t, func(b *bench) {
		executeScript(b, "1042", refunded(false, nil))
		runID := b.lostAt(plainWrite, afterStep)
		after := b.process(noNewOperation{b.store}, nil)
		defer after.Close()
		b.sweepOnce(after)
		expectSentOnceAndParked(b, runID, refundPath)
	})
}

// @obligation AC-31
func TestAC31ASentWriteBesideAFailedSiblingStillParksItsRun(t *testing.T) {
	inBubble(t, func(b *bench) {
		b.stub.On(besidePath, outputs(map[string]any{"id": refundMade}))
		b.stub.On("both.look", outputs(map[string]any{"id": refundMade}))
		runID := b.lostAt(besideLook, afterStep)
		failed := store.StepResult{Path: "both.look", Status: events.StatusFailed, Attempt: 1, Error: brokenMessage}
		if err := b.store.SaveStep(runID, failed.Path, failed); err != nil {
			b.t.Fatal(err)
		}
		after := b.process(b.store, nil)
		defer after.Close()
		b.sweepOnce(after)
		expectSentOnceAndParked(b, runID, besidePath)
	})
}
