package engine_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const payMessage = `{"id":"refund","kind":"tool","tool":"pay/post-message","access":"write","connection":"pay",` +
	`"hosts":["api.vendor.test"]}`

func TestAC10AC35ALiveWriteWithNoMechanismThatDropsParksAsUnknownAndIsSentOnce(t *testing.T) {
	inBubble(t, func(b *bench) {
		v := onVendorEngine(b)
		v.vendor.Script(vendortest.Answer{Execute: true, Drop: true})
		runID := b.runToRest(decodePlan(t, payPlan(payMessage)), map[string]any{})
		expect(t, "status", b.status(runID), store.RunParked)
		unresolved, err := b.store.Unresolved(runID)
		if err != nil || len(unresolved) != 1 || unresolved[0].Status != store.OpUnknown {
			t.Fatalf("one unknown operation, got %+v, %v", unresolved, err)
		}
		b.engine.Wait()
		expect(t, "requests while parked", len(v.vendor.Seen()), 1)
		expect(t, "executions", v.vendor.Executed(), 1)
	})
}

func TestAC13ALiveIdempotentWriteWhoseAnswerDropsIsAskedOnceMoreAndSettlesWithTheReplay(t *testing.T) {
	inBubble(t, func(b *bench) {
		v := onVendorEngine(b)
		v.vendor.Script(vendortest.Answer{Execute: true, Drop: true, Body: `{"id":"re_1"}`},
			vendortest.Answer{Execute: true, Body: `{"id":"re_2"}`})
		runID := b.runToRest(decodePlan(t, payPlan(payWrite)), map[string]any{})
		expect(t, "status", b.status(runID), store.RunCompleted)
		expect(t, "output", asText(t, b.stepResult(runID, "refund").Output), `{"id":"re_1"}`)
		expect(t, "requests", len(v.vendor.Seen()), 2)
		expect(t, "executions", v.vendor.Executed(), 1)
	})
}
