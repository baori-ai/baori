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

const (
	providerDown = "the provider is down"
	referenceKey = "reference"
	manualQueue  = "manual"
)

func providerFails(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
	return wire.ExecuteResponse{}, &wire.CallError{Message: providerDown}
}

func refundOf(amount any) map[string]any {
	return map[string]any{orderKey: "1042", amountKey: amount}
}

// approvedThenFailed runs a write approved at 140, or at what the change says, whose provider fails, so the run reaches
// the fallback mapped to the given input.
func approvedThenFailed(b *bench, change, fallback map[string]any) string {
	b.t.Helper()
	b.stub.On(refundPath, workertest.Script{
		Map: func(req wire.MapRequest) (wire.MapResponse, error) {
			return wire.MapResponse{Input: refundInput(req)}, nil
		},
		Execute: providerFails,
	})
	b.stub.On(manualPath, workertest.Script{
		Map: func(wire.MapRequest) (wire.MapResponse, error) { return wire.MapResponse{Input: fallback}, nil },
	})
	ask := strings.Replace(plainBind, `"binds"`, `"canChange":["amount"],"binds"`, 1)
	runID := b.runToRest(planOf(b.t, ask, boundWrite), nil)
	b.answer(pendingApproval(b).ID, approveWith(change))
	return runID
}

func expectFallbackRefused(b *bench, runID string) {
	b.t.Helper()
	res := b.stepResult(runID, manualPath)
	expect(b.t, "fallback outcome", res.Status, store.StepRefused)
	expect(b.t, "fallback sends", len(b.stub.CallsTo(workertest.EndpointExecute, manualPath)), 0)
	expect(b.t, "approval.refused events", len(named(b.events(runID), events.NameApprovalRefused)), 1)
	expect(b.t, "run status", b.status(runID), store.RunFailed)
	b.expectValidStream(runID)
}

// @obligation AC-38
func TestAFallbackThatLeavesTheApprovedValuesIsRefused(t *testing.T) {
	lowered := map[string]any{amountKey: 120.0}
	cases := []struct {
		name     string
		change   map[string]any
		fallback map[string]any
	}{
		{"a far higher amount", nil, refundOf(99999.0)},
		{"another order", nil, map[string]any{orderKey: "7", amountKey: 140.0}},
		{"an approved field left out", nil, map[string]any{orderKey: "1042"}},
		{"the amount held as text", nil, refundOf("140")},
		{"the amount before the approver lowered it", lowered, refundOf(140.0)},
		{"an extra field does not excuse a changed one", nil, map[string]any{orderKey: "1042", amountKey: 1.0, "note": "x"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				expectFallbackRefused(b, approvedThenFailed(b, tc.change, tc.fallback))
			})
		})
	}
}

// @obligation AC-38
func TestAFallbackCarryingTheApprovedValuesRuns(t *testing.T) {
	cases := []struct {
		name     string
		change   map[string]any
		fallback map[string]any
		sent     string
	}{
		{"the amount as approved", nil, refundOf(140.0), `"amount":140`},
		{"the amount the approver lowered it to", map[string]any{amountKey: 120.0}, refundOf(120.0), `"amount":120`},
		{"with a field the approved write does not have", nil, map[string]any{
			orderKey: "1042", amountKey: 140.0, "queue": manualQueue,
		}, `"queue":"manual"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				t := b.t
				runID := approvedThenFailed(b, tc.change, tc.fallback)
				expect(t, "run status", b.status(runID), store.RunCompleted)
				calls := b.stub.CallsTo(workertest.EndpointExecute, manualPath)
				if len(calls) != 1 || !strings.Contains(string(calls[0].Raw), tc.sent) {
					t.Errorf("got %+v, want one send with %s", calls, tc.sent)
				}
				expect(t, "approval.refused events", len(named(b.events(runID), events.NameApprovalRefused)), 0)
				b.expectValidStream(runID)
			})
		})
	}
}

// scriptFailedRefund makes the example refund's provider fail and maps its fallback the way the agent does, or to a
// fixed amount when one is given.
func scriptFailedRefund(b *bench, amount any) {
	b.stub.On(refundPath, workertest.Script{
		Map: func(req wire.MapRequest) (wire.MapResponse, error) {
			return wire.MapResponse{Input: refundOf(numberAt(req.Context, "largeRefund", amountKey))}, nil
		},
		Execute: providerFails,
	})
	b.stub.On(manualPath, workertest.Script{
		Map: func(req wire.MapRequest) (wire.MapResponse, error) {
			mapped := amount
			if mapped == nil {
				mapped = numberAt(req.Context, "largeRefund", amountKey)
			}
			return wire.MapResponse{Input: refundOf(mapped)}, nil
		},
		Execute: func(_ context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			input, _ := req.Input.(map[string]any)
			return wire.ExecuteResponse{
				Output: map[string]any{"ok": true, amountKey: input[amountKey], referenceKey: manualQueue},
			}, nil
		},
	})
}

// @obligation AC-38
func TestTheRefundPlansFallbackRunsAfterAFailedWriteWithTheApprovedValues(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		scriptRefund(b, 140)
		scriptFailedRefund(b, nil)
		runID := b.runToRest(refundPlan(t), refundTicket())
		b.answer(pendingApproval(b).ID, approveWith(map[string]any{amountKey: 120.0}))
		expect(t, "run status", b.status(runID), store.RunCompleted)
		expect(t, "fallback.used events", len(named(b.events(runID), events.NameFallbackUsed)), 1)
		calls := b.stub.CallsTo(workertest.EndpointExecute, manualPath)
		if len(calls) != 1 || !strings.Contains(string(calls[0].Raw), `"amount":120`) {
			t.Errorf("got %+v, want the fallback to send the approved 120", calls)
		}
		result, _ := lastEvent(t, b.events(runID)).Result.(map[string]any)
		expect(t, "the result's amount", result[amountKey], any(120.0))
		b.expectValidStream(runID)
	})
}

// @obligation AC-38
func TestTheRefundPlansFallbackIsRefusedWithAnotherAmount(t *testing.T) {
	inBubble(t, func(b *bench) {
		scriptRefund(b, 140)
		scriptFailedRefund(b, 99999.0)
		runID := b.runToRest(refundPlan(b.t), refundTicket())
		b.answer(pendingApproval(b).ID, approveWith(nil))
		expect(b.t, "primary sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 1)
		expectFallbackRefused(b, runID)
	})
}

func TestAFallbackOfAWriteWhoseApprovalFailedIsRefused(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On(askPath, brokenCondition())
		b.stub.On(refundPath, workertest.Script{
			Map: func(wire.MapRequest) (wire.MapResponse, error) {
				return wire.MapResponse{}, &wire.CallError{Message: brokenMessage}
			},
		})
		b.stub.On(manualPath, mapRefundOf(140.0))
		runID := b.runToRest(planOf(t, failingAsk+`,"optional":true}`, boundWrite), nil)
		expect(t, "approval", b.stepResult(runID, askPath).Status, events.StatusFailed)
		expectFallbackRefused(b, runID)
	})
}

func TestAFallbackOfAFallbackIsHeldToTheApprovalToo(t *testing.T) {
	const thirdPath = manualPath + ".third"
	third := `"orUse":{"id":"third","kind":"tool","tool":"third-way","access":"write"}`
	chained := strings.Replace(boundWrite, `"access":"write"}}`, `"access":"write",`+third+`}}`, 1)
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On(refundPath, workertest.Script{Map: mapRefundOf(140.0).Map, Execute: providerFails})
		b.stub.On(manualPath, workertest.Script{Map: mapRefundOf(140.0).Map, Execute: providerFails})
		b.stub.On(thirdPath, mapRefundOf(99999.0))
		runID := b.runToRest(planOf(t, plainBind, chained), nil)
		b.answer(pendingApproval(b).ID, approveWith(nil))
		expect(t, "third outcome", b.stepResult(runID, thirdPath).Status, store.StepRefused)
		expect(t, "third sends", len(b.stub.CallsTo(workertest.EndpointExecute, thirdPath)), 0)
		expect(t, "the second way sends", len(b.stub.CallsTo(workertest.EndpointExecute, manualPath)), 1)
	})
}

func TestAFallbackThatDoesNotWriteIsNotHeldToTheApproval(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		readFallback := strings.Replace(boundWrite, `"tool":"manual-refund","access":"write"`,
			`"tool":"look","access":"read"`, 1)
		b.stub.On(refundPath, workertest.Script{Map: mapRefundOf(140.0).Map, Execute: providerFails})
		b.stub.On(manualPath, mapRefundOf(99999.0))
		runID := b.runToRest(planOf(t, plainBind, readFallback), nil)
		b.answer(pendingApproval(b).ID, approveWith(nil))
		expect(t, "run status", b.status(runID), store.RunCompleted)
		expect(t, "fallback sends", len(b.stub.CallsTo(workertest.EndpointExecute, manualPath)), 1)
	})
}

func TestAFallbackOfASkippedApprovalIsHeldToWhatTheSkipRecorded(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On(askPath, workertest.Script{
			Condition: func(wire.ConditionRequest) (wire.ConditionResponse, error) {
				return wire.ConditionResponse{Result: false}, nil
			},
		})
		b.stub.On(refundPath, workertest.Script{Map: mapRefundOf(140.0).Map, Execute: providerFails})
		b.stub.On(manualPath, mapRefundOf(99999.0))
		runID := b.runToRest(planOf(t, failingAsk+`}`, boundWrite), refundOf(140.0))
		expect(t, "run status", b.status(runID), store.RunFailed)
		expect(t, "fallback sends", len(b.stub.CallsTo(workertest.EndpointExecute, manualPath)), 0)
		expect(t, "refusals", len(named(b.events(runID), events.NameApprovalRefused)), 1)
	})
}

func TestAnApprovedWritesFallbackNeverRunsAfterAnUnknownOutcome(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On(refundPath, workertest.Script{
			Map: func(req wire.MapRequest) (wire.MapResponse, error) {
				return wire.MapResponse{Input: refundInput(req)}, nil
			},
			Execute: noAnswer,
		})
		b.stub.On(manualPath, mapRefundOf(140.0))
		runID := b.runToRest(planOf(t, plainBind, boundWrite), nil)
		b.answer(pendingApproval(b).ID, approveWith(nil))
		expect(t, "run status", b.status(runID), store.RunParked)
		expect(t, "fallback sends", len(b.stub.CallsTo(workertest.EndpointExecute, manualPath)), 0)
		expect(t, "fallback.used events", len(named(b.events(runID), events.NameFallbackUsed)), 0)
	})
}
