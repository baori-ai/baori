package engine_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

// @obligation AC-46
func TestAFieldAddedToAnApprovedWriteAsNullIsRefused(t *testing.T) {
	b, _ := overHTTP(t)
	maps := 0
	b.stub.On(refundPath, workertest.Script{
		Map: func(wire.MapRequest) (wire.MapResponse, error) {
			maps++
			input := refundOf(140.0)
			if maps > 1 {
				input[noteKey] = nil
			}
			return wire.MapResponse{Input: input}, nil
		},
	})
	runID := b.runToRest(planOf(t, plainBind, loneWrite), nil)
	b.answer(pendingApproval(b).ID, approveWith(nil))
	expect(t, "write", b.stepResult(runID, refundPath).Status, store.StepRefused)
	expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
	found := b.events(runID)
	expect(t, "approval.refused events", len(named(found, events.NameApprovalRefused)), 1)
	expect(t, "write.sent events", len(named(found, events.NameWriteSent)), 0)
	expect(t, "run status", b.status(runID), store.RunFailed)
	b.expectValidStream(runID)
}

// @obligation AC-46
func TestAFallbackMayStillAddANullFieldOfItsOwn(t *testing.T) {
	b, _ := overHTTP(t)
	fallback := refundOf(140.0)
	fallback[noteKey] = nil
	runID := approvedThenFailed(b, nil, fallback)
	expect(t, "fallback sends", len(b.stub.CallsTo(workertest.EndpointExecute, manualPath)), 1)
	expect(t, "fallback", b.stepResult(runID, manualPath).Status, events.StatusDone)
	expect(t, "approval.refused events", len(named(b.events(runID), events.NameApprovalRefused)), 0)
}
