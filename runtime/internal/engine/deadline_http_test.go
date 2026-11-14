package engine_test

import (
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

func timedRead(limit string) string {
	return strings.Replace(payRead, `"access":"read"`, `"access":"read","timeout":"`+limit+`"`, 1)
}

func TestAC7ALiveReadAnsweringAt45sUnderA60sStepTimeoutFinishes(t *testing.T) {
	inBubble(t, func(b *bench) {
		v := onVendorEngine(b)
		v.vendor.Script(vendortest.Answer{Delay: 45 * time.Second, Body: thingAnswer})
		start := time.Now()
		runID := b.runToRest(decodePlan(t, payPlan(timedRead("60s"))), map[string]any{})
		expect(t, "status", b.status(runID), store.RunCompleted)
		expect(t, "took", time.Since(start), 45*time.Second)
	})
}

func TestAC8ALiveReadAnsweringAt20sUnderA10sStepTimeoutFailsAt10sWithTheTimeLimit(t *testing.T) {
	inBubble(t, func(b *bench) {
		v := onVendorEngine(b)
		v.vendor.Script(vendortest.Answer{Delay: 20 * time.Second, Body: thingAnswer})
		start := time.Now()
		runID := b.runToRest(decodePlan(t, payPlan(timedRead("10s"))), map[string]any{})
		expect(t, "status", b.status(runID), store.RunFailed)
		finished := typed(b.events(runID), events.TypeStepFinished)
		if len(finished) != 1 || !strings.Contains(finished[0].Error, "time limit") {
			t.Errorf("the step must fail with the time limit sentence, got %+v", finished)
		}
		if took := time.Since(start); took != 10*time.Second {
			t.Errorf("the step must end at 10s, got %s", took)
		}
	})
}
