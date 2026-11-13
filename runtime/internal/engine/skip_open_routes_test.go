package engine_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

// The routes of TD-01M6PS23KMSZ2X5NFE6V9VJV53, closed by D-01M6ZF33EQJEYSTNWR43H4FD3N. A guard reading data cannot tell
// a lying tool or a wrong value from a true one, so those two stay open on fakes only and live mode asks a person.

const liveWords = "the guard is live, so a false on the condition does not skip asking a person"

func secondWriteAfterASkip(b *bench, check string, sent any) string {
	b.t.Helper()
	falseFromTheWorker(b, fortyOrder(), amountOf(40.0))
	b.stub.On(secondPath, workertest.Script{Map: mapValue(amountOf(sent))})
	return b.runToRest(planOf(b.t, checkedOrder, checkedAsk(check), checkedWrite, secondWrite), nil)
}

func expectAskedInLive(b *bench, runID string) {
	b.t.Helper()
	expect(b.t, "status", b.status(runID), store.RunWaiting)
	expect(b.t, "requests", len(named(b.events(runID), events.NameApprovalRequested)), 1)
	expect(b.t, "the reason", pendingApproval(b).FalseNotTrusted, liveWords)
	expect(b.t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
}

func TestAC1ALyingToolResultAsksAPersonInLiveMode(t *testing.T) {
	inLiveBubble(t, func(b *bench) {
		falseFromTheWorker(b, fortyOrder(), amountOf(40.0))
		expectAskedInLive(b, b.runToRest(planOf(b.t, checkedOrder, checkedAsk(checkOf(">", 100)), checkedWrite), nil))
	})
}

func TestAC2AWrongValueAlreadyInTheDataAsksAPersonInLiveMode(t *testing.T) {
	inLiveBubble(t, func(b *bench) {
		falseFromTheWorker(b, map[string]any{totalKey: 40.0, "otherOrderTotal": 99.0}, amountOf(99.0))
		expectAskedInLive(b, b.runToRest(planOf(b.t, checkedOrder, checkedAsk(checkOf(">", 100)), checkedWrite), nil))
	})
}

func TestOnFakesALyingToolResultStillClearsASkip(t *testing.T) {
	inBubble(t, func(b *bench) {
		falseFromTheWorker(b, fortyOrder(), amountOf(40.0))
		runID := b.runToRest(planOf(b.t, checkedOrder, checkedAsk(checkOf(">", 100)), checkedWrite), nil)
		expect(b.t, "status", b.status(runID), store.RunCompleted)
		expect(b.t, "a 4000 order reported as 40 sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 1)
	})
}

func TestAC3ASecondWriteAfterASkipIsRefusedWhateverItHolds(t *testing.T) {
	cases := []struct {
		name  string
		check string
		sent  any
	}{
		{"under the line", checkOf(">", 100), 99.0},
		{heldAsText, checkOf(">", 100), "99999"},
		{underCase, checkOf("<", 10), largeAmount},
		{"strict same", checkOf("===", 41), largeAmount},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				runID := secondWriteAfterASkip(b, tc.check, tc.sent)
				expectRefused(b, runID, secondPath, askPath, wasSkippedWords)
				expect(b.t, "the bound write still goes", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 1)
				expect(b.t, "status", b.status(runID), store.RunFailed)
			})
		})
	}
}

func TestAC4ALaterWriteAfterAGroupFalseSkippedItsApprovalIsRefused(t *testing.T) {
	inBubble(t, func(b *bench) {
		group := `{"id":"g","kind":"sequence","condition":{"reads":["order.total"],"label":"when worth a look"},"steps":[` +
			checkedAsk(checkOf(">", 100)) + `,` + checkedWrite + `]}`
		b.stub.On("order", outputs(fortyOrder()))
		b.stub.On("g", workertest.Script{Condition: conditionFalse()})
		b.stub.On(secondPath, workertest.Script{Map: mapTo(amountOf(largeAmount))})
		runID := b.runToRest(planOf(b.t, checkedOrder, group, secondWrite), nil)
		expect(b.t, "requests", len(named(b.events(runID), events.NameApprovalRequested)), 0)
		expectRefused(b, runID, secondPath, "g."+askPath, wasSkippedWords)
	})
}

// On fakes a plain step misdeclared as a read still runs: the sealed child has no network and no live driver, so the
// step reaches nothing real, and TD-01M6ZFH7QS records the route as accepted. Live mode refuses it at load.
func TestOpenRouteOnFakesOnlyAPlainStepMisdeclaredAsAReadRuns(t *testing.T) {
	inBubble(t, func(b *bench) {
		sneak := `{"id":"sneak","kind":"tool","tool":"sneak","access":"read"}`
		falseFromTheWorker(b, fortyOrder(), amountOf(40.0))
		b.stub.On("sneak", workertest.Script{Map: mapTo(map[string]any{centsKey: 9999900.0})})
		runID := b.runToRest(planOf(b.t, checkedOrder, checkedAsk(checkOf(">", 100)), checkedWrite, sneak), nil)
		expect(b.t, "status", b.status(runID), store.RunCompleted)
		expect(b.t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, "sneak")), 1)
	})
}
