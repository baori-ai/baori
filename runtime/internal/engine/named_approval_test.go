package engine_test

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

// These plan fragments are what the compiler emits for the flows named in the tests, with the fields the guard does not
// read at this point left out. The compiler looks only at a flow's own lines, so it lets both through.
const (
	peekWithIssue = `{"id":"peek","kind":"tool","tool":"peek-refund","service":"pay","access":"read",` +
		`"reads":["input.orderId"],"orUse":{"id":"issue","kind":"tool","tool":"issue-refund","service":"pay",` +
		`"access":"write","reads":["input.orderId"],"reconcile":true,"approval":"shown"}}`
	shownBindsManual = `{"id":"shown","kind":"approval","approval":"shown","approvers":["lead"],"via":{"email":true},` +
		`"binds":"manual"}`
	manualStep = `{"id":"manual","kind":"tool","tool":"manual-refund","service":"pay","access":"write",` +
		`"reads":["input.orderId"]}`
	issueStep = `{"id":"issue","kind":"tool","tool":"issue-refund","service":"pay","access":"write",` +
		`"reads":["input.orderId"],"reconcile":true,"approval":"shown"}`
	fallbackIssuePath = "peek.issue"
	issuePath         = "issue"
	manualStepPath    = "manual"
	peekPath          = "peek"
)

func mapsTo(input map[string]any) workertest.Script {
	return workertest.Script{
		Map: func(wire.MapRequest) (wire.MapResponse, error) { return wire.MapResponse{Input: input}, nil },
	}
}

func expectNamedWriteRefused(b *bench, runID, path string) {
	b.t.Helper()
	res := b.stepResult(runID, path)
	expect(b.t, "write outcome", res.Status, store.StepRefused)
	if !strings.Contains(res.Error, "shown") {
		b.t.Errorf("the refusal says %q, want it to name the approval", res.Error)
	}
	expect(b.t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, path)), 0)
	expect(b.t, "approval.refused events", len(named(b.events(runID), events.NameApprovalRefused)), 1)
	expect(b.t, "run status", b.status(runID), store.RunFailed)
	b.expectValidStream(runID)
}

// The flow is .step(PeekRefund).orUse(IssueRefund), with no approval in the plan at all.
//
// @obligation AC-40
func TestAWriteNamingAnApprovalAsTheFallbackOfAnUnboundStepIsRefused(t *testing.T) {
	inBubble(t, func(b *bench) {
		b.stub.On(peekPath, workertest.Script{Execute: providerFails})
		b.stub.On(fallbackIssuePath, mapsTo(refundOf(99999.0)))
		runID := b.runToRest(planOf(b.t, peekWithIssue), nil)
		expectNamedWriteRefused(b, runID, fallbackIssuePath)
	})
}

// The flow is .approval(X).step(ManualRefund).step(IssueRefund): the first write took the binding.
//
// @obligation AC-40
func TestAWriteNamingAnApprovalThatAnEarlierWriteTookIsRefused(t *testing.T) {
	inBubble(t, func(b *bench) {
		b.stub.On(manualStepPath, mapsTo(refundOf(140.0)))
		b.stub.On(issuePath, mapsTo(refundOf(99999.0)))
		runID := b.runToRest(planOf(b.t, shownBindsManual, manualStep, issueStep), nil)
		b.answer(pendingApproval(b).ID, approveWith(nil))
		expect(b.t, "the bound write's sends", len(b.stub.CallsTo(workertest.EndpointExecute, manualStepPath)), 1)
		expectNamedWriteRefused(b, runID, issuePath)
	})
}

// @obligation AC-40
func TestAWriteBoundByAnotherApprovalThanTheOneItNamesIsRefused(t *testing.T) {
	inBubble(t, func(b *bench) {
		ask := `{"id":"other","kind":"approval","approvers":["lead"],"via":{"email":true},"binds":"issue"}`
		b.stub.On(issuePath, mapsTo(refundOf(140.0)))
		runID := b.runToRest(planOf(b.t, ask, issueStep), nil)
		b.answer(pendingApproval(b).ID, approveWith(nil))
		expectNamedWriteRefused(b, runID, issuePath)
	})
}

// @obligation AC-40
func TestAWriteNamingAnApprovalThatBindsItRuns(t *testing.T) {
	inBubble(t, func(b *bench) {
		ask := strings.Replace(shownBindsManual, `"binds":"manual"`, `"binds":"issue"`, 1)
		b.stub.On(issuePath, mapsTo(refundOf(140.0)))
		runID := b.runToRest(planOf(b.t, ask, issueStep), nil)
		b.answer(pendingApproval(b).ID, approveWith(nil))
		expect(b.t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, issuePath)), 1)
		expect(b.t, "run status", b.status(runID), store.RunCompleted)
	})
}

// @obligation AC-40
func TestAWriteNamingAnApprovalThatWasSkippedRuns(t *testing.T) {
	inBubble(t, func(b *bench) {
		conditioned := `"condition":{"reads":["a"],"check":{"read":"input","op":"===","value":"never"}},"binds":"issue"`
		ask := strings.Replace(shownBindsManual, `"binds":"manual"`, conditioned, 1)
		b.stub.On("shown", workertest.Script{
			Condition: func(wire.ConditionRequest) (wire.ConditionResponse, error) { return wire.ConditionResponse{}, nil },
		})
		b.stub.On(issuePath, mapsTo(refundOf(140.0)))
		runID := b.runToRest(planOf(b.t, ask, issueStep), refundOf(140.0))
		expect(b.t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, issuePath)), 1)
		expect(b.t, "run status", b.status(runID), store.RunCompleted)
	})
}

// @obligation AC-40
func TestAFallbackNamingTheApprovalOfItsOriginRuns(t *testing.T) {
	inBubble(t, func(b *bench) {
		ask := strings.Replace(shownBindsManual, `"binds":"manual"`, `"binds":"refund"`, 1)
		write := `{"id":"refund","kind":"tool","tool":"issue-refund","access":"write",` +
			`"orUse":{"id":"manualRefund","kind":"tool","tool":"manual-refund","access":"write","approval":"shown"}}`
		b.stub.On(refundPath, workertest.Script{
			Map:     func(wire.MapRequest) (wire.MapResponse, error) { return wire.MapResponse{Input: refundOf(140.0)}, nil },
			Execute: providerFails,
		})
		b.stub.On(manualPath, mapsTo(refundOf(140.0)))
		runID := b.runToRest(planOf(b.t, ask, write), nil)
		b.answer(pendingApproval(b).ID, approveWith(nil))
		expect(b.t, "the fallback's sends", len(b.stub.CallsTo(workertest.EndpointExecute, manualPath)), 1)
		expect(b.t, "run status", b.status(runID), store.RunCompleted)
	})
}
