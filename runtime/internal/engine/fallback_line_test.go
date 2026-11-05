package engine_test

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const centsKey = "cents"

// skipThenFallback runs a skip of the approval on order.total > 100 at a total of 40, a provider that fails, and a
// fallback mapped to what is given. It carries the approved amount, so only its own field can differ.
func skipThenFallback(b *bench, fallback map[string]any) string {
	b.t.Helper()
	b.stub.On("order", outputs(map[string]any{totalKey: 40.0}))
	b.stub.On(askPath, workertest.Script{Condition: conditionFalse()})
	b.stub.On(refundPath, workertest.Script{Map: mapTo(map[string]any{amountKey: 40.0}), Execute: providerFails})
	b.stub.On(manualPath, workertest.Script{Map: mapTo(fallback)})
	return b.runToRest(planOf(b.t, checkedOrder, checkedAsk(checkOf(">", 100)), boundWrite), nil)
}

func TestAFallbacksOwnNumberOverTheLineOfASkipIsStoppedWithAStatedFailure(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		runID := skipThenFallback(b, map[string]any{amountKey: 40.0, centsKey: 9999900.0})
		expect(t, "run status", b.status(runID), store.RunFailed)
		expect(t, "fallback sends", len(b.stub.CallsTo(workertest.EndpointExecute, manualPath)), 0)
		res := b.stepResult(runID, manualPath)
		expect(t, "fallback outcome", res.Status, store.StepRefused)
		for _, part := range []string{askPath, centsKey, "9999900", "order.total > 100"} {
			if !strings.Contains(res.Error, part) {
				t.Errorf("got %q, want it to name %s", res.Error, part)
			}
		}
		expect(t, "refusals", len(named(b.events(runID), events.NameApprovalRefused)), 1)
	})
}

func TestAFallbacksOwnNumberUnderTheLineOfASkipGoesOut(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		runID := skipThenFallback(b, map[string]any{amountKey: 40.0, centsKey: 99.0})
		expect(t, "run status", b.status(runID), store.RunCompleted)
		expect(t, "fallback sends", len(b.stub.CallsTo(workertest.EndpointExecute, manualPath)), 1)
		expect(t, "refusals", len(named(b.events(runID), events.NameApprovalRefused)), 0)
	})
}

func TestAFallbacksOwnNumberExactlyAtTheLineOfASkipGoesOutUnderOver(t *testing.T) {
	inBubble(t, func(b *bench) {
		runID := skipThenFallback(b, map[string]any{amountKey: 40.0, centsKey: 100.0})
		expect(b.t, "fallback sends", len(b.stub.CallsTo(workertest.EndpointExecute, manualPath)), 1)
		expect(b.t, "run status", b.status(runID), store.RunCompleted)
	})
}

func TestAFallbackUnderAnApprovalAPersonAnsweredKeepsItsOwnLargeField(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		runID := approvedThenFailed(b, nil, map[string]any{orderKey: "1042", amountKey: 140.0, centsKey: 9999900.0})
		expect(t, "run status", b.status(runID), store.RunCompleted)
		expect(t, "fallback sends", len(b.stub.CallsTo(workertest.EndpointExecute, manualPath)), 1)
	})
}
