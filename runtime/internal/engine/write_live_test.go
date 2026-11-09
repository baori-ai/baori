package engine_test

import (
	"context"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const deniedWords = "IssueRefund was denied (ERR_ACCESS_DENIED): access to this API has been restricted"

func deniedWrite(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
	return wire.ExecuteResponse{}, &wire.CallError{Message: deniedWords}
}

// approvedThenDenied runs a write a person approved whose worker answers a stated denial, with a fallback behind it.
func approvedThenDenied(b *bench) string {
	b.t.Helper()
	b.stub.On(refundPath, workertest.Script{
		Map: func(req wire.MapRequest) (wire.MapResponse, error) {
			return wire.MapResponse{Input: refundInput(req)}, nil
		},
		Execute: deniedWrite,
	})
	b.stub.On(manualPath, workertest.Script{Map: mapTo(refundOf(140.0))})
	ask := strings.Replace(plainBind, `"binds"`, `"canChange":["amount"],"binds"`, 1)
	runID := b.runToRest(planOf(b.t, ask, boundWrite), nil)
	b.answer(pendingApproval(b).ID, approveWith(nil))
	return runID
}

func TestAC1InLiveModeADeniedWriteParksWithNoFallback(t *testing.T) {
	inLiveBubble(t, func(b *bench) {
		t := b.t
		runID := approvedThenDenied(b)
		expect(t, "status", b.status(runID), store.RunParked)
		expect(t, "fallback sends", len(b.stub.CallsTo(workertest.EndpointExecute, manualPath)), 0)
		expect(t, "fallback.used", len(named(b.events(runID), events.NameFallbackUsed)), 0)
		unresolved, err := b.store.Unresolved(runID)
		if err != nil || len(unresolved) != 1 || unresolved[0].Status != store.OpUnknown {
			t.Errorf("got %+v, %v, want one unknown operation", unresolved, err)
		}
		b.expectValidStream(runID)
	})
}

func TestAC2OnFakesADeniedWriteOpensItsFallback(t *testing.T) {
	inBubble(t, func(b *bench) {
		runID := approvedThenDenied(b)
		expect(b.t, "status", b.status(runID), store.RunCompleted)
		expect(b.t, "fallback sends", len(b.stub.CallsTo(workertest.EndpointExecute, manualPath)), 1)
		expect(b.t, "fallback.used", len(named(b.events(runID), events.NameFallbackUsed)), 1)
	})
}
