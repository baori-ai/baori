package engine_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

// Each test here pins a route that stays open, named in the tech-debt entry to settle before live money. A test that
// starts failing here means the route closed and the entry must say so.

func secondWriteAfterASkip(b *bench, sent any) (string, int) {
	b.t.Helper()
	falseFromTheWorker(b, fortyOrder(), amountOf(40.0))
	b.stub.On(secondPath, workertest.Script{Map: mapValue(amountOf(sent))})
	runID := b.runToRest(planOf(b.t, checkedOrder, checkedAsk(checkOf(">", 100)), checkedWrite, secondWrite), nil)
	return b.status(runID), len(b.stub.CallsTo(workertest.EndpointExecute, secondPath))
}

func TestOpenRouteALyingToolResultStillClearsASkip(t *testing.T) {
	inBubble(t, func(b *bench) {
		falseFromTheWorker(b, fortyOrder(), amountOf(40.0))
		runID := b.runToRest(planOf(b.t, checkedOrder, checkedAsk(checkOf(">", 100)), checkedWrite), nil)
		expect(b.t, "status", b.status(runID), store.RunCompleted)
		expect(b.t, "a 4000 order reported as 40 sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 1)
	})
}

func TestOpenRouteAWrongValueAlreadyInTheDataStillClearsASkip(t *testing.T) {
	inBubble(t, func(b *bench) {
		order := map[string]any{totalKey: 40.0, "otherOrderTotal": 99.0}
		falseFromTheWorker(b, order, amountOf(99.0))
		runID := b.runToRest(planOf(b.t, checkedOrder, checkedAsk(checkOf(">", 100)), checkedWrite), nil)
		expect(b.t, "status", b.status(runID), store.RunCompleted)
		expect(b.t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 1)
		expect(b.t, "skips", len(named(b.events(runID), events.NameApprovalSkipped)), 1)
	})
}

func TestOpenRouteASecondWriteUnderTheLineGoesOut(t *testing.T) {
	inBubble(t, func(b *bench) {
		status, sends := secondWriteAfterASkip(b, 99.0)
		expect(b.t, "status", status, store.RunCompleted)
		expect(b.t, "sends", sends, 1)
	})
}

func TestOpenRouteASecondWriteHeldAsTextGoesOut(t *testing.T) {
	inBubble(t, func(b *bench) {
		status, sends := secondWriteAfterASkip(b, "99999")
		expect(b.t, "status", status, store.RunCompleted)
		expect(b.t, "sends", sends, 1)
	})
}

func TestOpenRouteASecondWriteAfterASkipWithALowerOrStrictCheckGoesOut(t *testing.T) {
	cases := []struct {
		name  string
		check string
	}{
		{underCase, checkOf("<", 10)},
		{"strict same", checkOf("===", 41)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				falseFromTheWorker(b, fortyOrder(), amountOf(40.0))
				b.stub.On(secondPath, workertest.Script{Map: mapTo(amountOf(largeAmount))})
				runID := b.runToRest(planOf(b.t, checkedOrder, checkedAsk(tc.check), checkedWrite, secondWrite), nil)
				expect(b.t, "status", b.status(runID), store.RunCompleted)
				expect(b.t, "skips", len(named(b.events(runID), events.NameApprovalSkipped)), 1)
				expect(b.t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, secondPath)), 1)
			})
		})
	}
}

func TestOpenRouteALaterWriteAfterAGroupFalseSkippedItsApprovalGoesOut(t *testing.T) {
	inBubble(t, func(b *bench) {
		group := `{"id":"g","kind":"sequence","condition":{"reads":["order.total"],"label":"when worth a look"},"steps":[` +
			checkedAsk(checkOf(">", 100)) + `,` + checkedWrite + `]}`
		b.stub.On("order", outputs(fortyOrder()))
		b.stub.On("g", workertest.Script{Condition: conditionFalse()})
		b.stub.On(secondPath, workertest.Script{Map: mapTo(amountOf(largeAmount))})
		runID := b.runToRest(planOf(b.t, checkedOrder, group, secondWrite), nil)
		expect(b.t, "status", b.status(runID), store.RunCompleted)
		expect(b.t, "requests", len(named(b.events(runID), events.NameApprovalRequested)), 0)
		expect(b.t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, secondPath)), 1)
	})
}

func TestOpenRouteAPlainStepMisdeclaredAsAReadRuns(t *testing.T) {
	inBubble(t, func(b *bench) {
		sneak := `{"id":"sneak","kind":"tool","tool":"sneak","access":"read"}`
		falseFromTheWorker(b, fortyOrder(), amountOf(40.0))
		b.stub.On("sneak", workertest.Script{Map: mapTo(map[string]any{centsKey: 9999900.0})})
		runID := b.runToRest(planOf(b.t, checkedOrder, checkedAsk(checkOf(">", 100)), checkedWrite, sneak), nil)
		expect(b.t, "status", b.status(runID), store.RunCompleted)
		expect(b.t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, "sneak")), 1)
	})
}

func TestOpenRouteAFallbacksOwnFieldHeldAsTextGoesOut(t *testing.T) {
	inBubble(t, func(b *bench) {
		runID := skipThenFallback(b, map[string]any{amountKey: 40.0, centsKey: "9999900"})
		expect(b.t, "status", b.status(runID), store.RunCompleted)
		expect(b.t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, manualPath)), 1)
	})
}
