package engine_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
)

const (
	refundIn = `{"id":"refund","kind":"tool","tool":"issue-refund","access":"write"}`
	// spareRefund is what a group does when it fails: it pays another way.
	spareRefund = `"orUse":{"id":"spare","kind":"tool","tool":"manual-refund","access":"write"}`
)

// sentBesideAway starts a parallel group of two reads that run away and a branch that holds a refund, in a guard
// process that dies as the answer of the refund comes back.
func (b *bench) sentBesideAway(armed *wakestest.Recorder, group string) string {
	b.t.Helper()
	alive := b.store
	b.store = &lostAnswer{dyingStore{Store: alive}}
	runID := b.startAway(&invoked{}, armed, group, afterStep)
	b.store = alive
	expectOpen(b, runID, store.OpSent)
	return runID
}

// A refund that was sent and never answered is not left behind because another branch of its group failed: the run
// waits for a person, whatever holds the refund, and pays no second time.
//
// @obligation AC-31
func TestAC31ASentWriteDeepInABranchParksItsRunWhenASiblingFailed(t *testing.T) {
	for name, branch := range map[string]string{
		"in a sequence":  sequenceBranch("s", refundIn),
		"in a sub-agent": agentBranch("s", refundIn),
	} {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				armed := &wakestest.Recorder{}
				b.stub.On("both.s.refund", outputs(map[string]any{"id": refundMade}))
				b.stub.On("both.spare", outputs(map[string]any{"id": refundMade}))
				b.stub.On("both.b0", failingTool())
				group := `{"id":"both","kind":"parallel",` + spareRefund + `,"steps":[` + toolBranch("b0") + `,` +
					toolBranch("b1") + `,` + branch + `]}`
				runID := b.sentBesideAway(armed, group)
				b.handle(armed, branchName(b.t, runID, 0))
				b.lambdaSweep(armed)
				b.handle(armed, branchName(b.t, runID, 1))
				b.lambdaSweep(armed)
				expectSentOnceAndParked(b, runID, "both.s.refund")
				expect(b.t, "sends of the fallback", b.sends("both.spare"), 0)
				expect(b.t, "sentences to a person", len(named(b.events(runID), events.NameRunParked)), 1)
				b.settledAsDone(runID)
				expect(b.t, "sends", b.sends("both.s.refund"), 1)
				expect(b.t, "the write", b.stepResult(runID, "both.s.refund").Status, events.StatusDone)
			})
		})
	}
}

// settledAsDone is a person who says the one open write of a run happened.
func (b *bench) settledAsDone(runID string) {
	b.t.Helper()
	e := b.process(b.store, nil)
	defer e.Close()
	parked, err := e.Parked()
	if err != nil || len(parked) != 1 || parked[0].RunID != runID {
		b.t.Fatalf("a person is asked for %+v (%v)", parked, err)
	}
	word := engine.Settlement{OperationID: parked[0].OperationID, Happened: true, By: personName}
	if _, err := e.Settle(runID, word); err != nil {
		b.t.Fatal(err)
	}
	e.Wait()
}
