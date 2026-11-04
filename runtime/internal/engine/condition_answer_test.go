package engine_test

import (
	"net/http"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	checkedGate = `{"id":"check","kind":"gate","condition":{"reads":["a"]}`
	gatePath    = "check"
	nullBody    = "null"
)

func malformedConditions() []string {
	return []string{
		`{}`, `{"result":null}`, `{"value":true}`, nullBody,
		`{"result":"true"}`, `{"result":"false"}`, `{"result":1}`, `{"result":0}`, `{"result":{}}`, `[]`,
	}
}

func answersCondition(body string) func(wire.ConditionRequest) (wire.ConditionResponse, error) {
	return func(wire.ConditionRequest) (wire.ConditionResponse, error) {
		return wire.ConditionResponse{}, &workertest.RawAnswer{Status: http.StatusOK, Body: body}
	}
}

func scriptBoundWrite(b *bench) {
	b.t.Helper()
	b.stub.On(refundPath, workertest.Script{
		Map: func(wire.MapRequest) (wire.MapResponse, error) {
			return wire.MapResponse{Input: refundOf(99999.0)}, nil
		},
	})
}

// @obligation AC-39
func TestAMalformedConditionAnswerFailsTheApprovalAndSendsNothing(t *testing.T) {
	for _, body := range malformedConditions() {
		t.Run(body, func(t *testing.T) {
			b, _ := overHTTP(t)
			b.stub.On(askPath, workertest.Script{Condition: answersCondition(body)})
			scriptBoundWrite(b)
			runID := b.runToRest(planOf(t, failingAsk+`}`, loneWrite), nil)
			expect(t, "approval", b.stepResult(runID, askPath).Status, events.StatusFailed)
			found := b.events(runID)
			expect(t, "approval.skipped events", len(named(found, events.NameApprovalSkipped)), 0)
			expect(t, "approval.requested events", len(named(found, events.NameApprovalRequested)), 0)
			expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
			expect(t, "run status", b.status(runID), store.RunFailed)
			b.expectValidStream(runID)
		})
	}
}

// @obligation AC-39
func TestAMalformedConditionAnswerRefusesTheWriteWhenThePlanCarriesOn(t *testing.T) {
	for _, tc := range planCarriesOn() {
		t.Run(tc.name, func(t *testing.T) {
			b, _ := overHTTP(t)
			b.stub.On(askPath, workertest.Script{Condition: answersCondition(`{}`)})
			scriptBoundWrite(b)
			runID := b.runToRest(planOf(t, failingAsk+tc.rest, loneWrite), nil)
			expect(t, "write outcome", b.stepResult(runID, refundPath).Status, store.StepRefused)
			expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
			expect(t, "run status", b.status(runID), store.RunFailed)
		})
	}
}

// @obligation AC-39
func TestAMalformedConditionAnswerAfterAChangeRefusesTheWrite(t *testing.T) {
	b, _ := overHTTP(t)
	calls := 0
	b.stub.On(askPath, workertest.Script{
		Condition: func(wire.ConditionRequest) (wire.ConditionResponse, error) {
			calls++
			if calls == 1 {
				return wire.ConditionResponse{Result: true}, nil
			}
			return answersCondition(`{}`)(wire.ConditionRequest{})
		},
		Map: func(wire.MapRequest) (wire.MapResponse, error) {
			return wire.MapResponse{Input: map[string]any{amountKey: 140.0}}, nil
		},
	})
	scriptBoundWrite(b)
	ask := `{"id":"large","kind":"approval","approvers":["lead"],"via":{"email":true},"binds":"refund",` +
		`"condition":{"reads":["order.total"]},"canChange":["amount"]}`
	runID := b.runToRest(planOf(t, ask, loneWrite), nil)
	b.answer(pendingApproval(b).ID, approveWith(map[string]any{amountKey: 120.0}))
	expect(t, "approval", b.stepResult(runID, askPath).Status, events.StatusFailed)
	expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
	expect(t, "run status", b.status(runID), store.RunFailed)
}

// @obligation AC-39
func TestAMalformedConditionAnswerFailsAGateAndReadsNeitherFalseNorTrue(t *testing.T) {
	endings := []struct{ name, rest string }{
		{"otherwise stop", `,"otherwise":{"action":"stop"}}`},
		{"otherwise handover", `,"otherwise":{"action":"handover","to":"support"}}`},
		{"carrying on", `,"otherwise":{"action":"continue"}}`},
		{"not required", `,"optional":true,"otherwise":{"action":"stop"}}`},
		{"a fallback", `,"otherwise":{"action":"stop"},"orUse":{"id":"backup","kind":"code"}}`},
	}
	for _, ending := range endings {
		for _, body := range malformedConditions() {
			t.Run(ending.name+" "+body, func(t *testing.T) {
				b, _ := overHTTP(t)
				b.stub.On(gatePath, workertest.Script{Condition: answersCondition(body)})
				runID := b.runToRest(planOf(t, checkedGate+ending.rest, codeB), nil)
				expect(t, "gate", b.stepResult(runID, gatePath).Status, events.StatusFailed)
				found := b.events(runID)
				expect(t, "gate.stopped events", len(named(found, events.NameGateStopped)), 0)
				expect(t, "the step after the gate", len(b.stub.CallsTo(workertest.EndpointExecute, "second")), 0)
				expect(t, "run status", b.status(runID), store.RunFailed)
				expect(t, "outcome", lastEvent(t, found).Outcome, events.OutcomeFailed)
				b.expectValidStream(runID)
			})
		}
	}
}

// @obligation AC-39
func TestAMalformedConditionAnswerOnAWriteDoesNotSendIt(t *testing.T) {
	b, _ := overHTTP(t)
	b.stub.On(refundPath, workertest.Script{Condition: answersCondition(`{}`)})
	write := `{"id":"refund","kind":"tool","tool":"issue-refund","access":"write","condition":{"reads":["a"]}}`
	runID := b.runToRest(planOf(t, write), nil)
	expect(t, "write", b.stepResult(runID, refundPath).Status, events.StatusFailed)
	expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
	expect(t, "run status", b.status(runID), store.RunFailed)
}

// @obligation AC-39
func TestAWellFormedFalseStillSkipsTheApproval(t *testing.T) {
	b, _ := overHTTP(t)
	b.stub.On(askPath, workertest.Script{Condition: answersCondition(`{"result":false}`)})
	scriptBoundWrite(b)
	runID := b.runToRest(planOf(t, failingAsk+`}`, loneWrite), nil)
	expect(t, "approval", b.stepResult(runID, askPath).Status, events.StatusSkipped)
	expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 1)
	expect(t, "run status", b.status(runID), store.RunCompleted)
}

// @obligation AC-39
func TestAMalformedMapAnswerFailsAnApprovalThatShowsValues(t *testing.T) {
	ask := `{"id":"large","kind":"approval","approvers":["lead"],"via":{"email":true},"shows":["amount"],"binds":"refund"}`
	for _, body := range []string{`{}`, `{"input":null}`, `{"input":"140"}`, `{"value":true}`, nullBody} {
		t.Run(body, func(t *testing.T) {
			b, _ := overHTTP(t)
			b.stub.On(askPath, workertest.Script{
				Map: func(wire.MapRequest) (wire.MapResponse, error) {
					return wire.MapResponse{}, &workertest.RawAnswer{Status: http.StatusOK, Body: body}
				},
			})
			scriptBoundWrite(b)
			runID := b.runToRest(planOf(t, ask, loneWrite), nil)
			expect(t, "approval", b.stepResult(runID, askPath).Status, events.StatusFailed)
			expect(t, "approval.requested events", len(named(b.events(runID), events.NameApprovalRequested)), 0)
			expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
			expect(t, "run status", b.status(runID), store.RunFailed)
		})
	}
}

// @obligation AC-39
func TestANullAnswerToAWriteIsNoAnswerAndParksTheRun(t *testing.T) {
	b, _ := overHTTP(t)
	nothing := &workertest.RawAnswer{Status: http.StatusOK, Body: nullBody}
	b.stub.On(refundPath, workertest.Script{Execute: alwaysFailsWith(nothing)})
	runID := b.runToRest(planOf(t, loneWrite), nil)
	expect(t, "write", b.stepResult(runID, refundPath).Status, events.StatusParked)
	expect(t, "run status", b.status(runID), store.RunParked)
}

// @obligation AC-39
func TestAGateTheWorkerCouldNotEvaluateFailsTheRunAndDoesNotStopIt(t *testing.T) {
	failures := []struct {
		name    string
		failure error
	}{
		{"the worker's error", &wire.CallError{Message: brokenMessage}},
		{"a server error", &workertest.RawAnswer{Status: http.StatusInternalServerError, Body: garbledBody}},
		{"a dropped connection", wire.ErrNoAnswer},
	}
	for _, tc := range failures {
		t.Run(tc.name, func(t *testing.T) {
			b, _ := overHTTP(t)
			b.stub.On(gatePath, workertest.Script{
				Condition: func(wire.ConditionRequest) (wire.ConditionResponse, error) {
					return wire.ConditionResponse{}, tc.failure
				},
			})
			runID := b.runToRest(planOf(t, checkedGate+`,"otherwise":{"action":"stop"}}`, codeB), nil)
			expect(t, "gate", b.stepResult(runID, gatePath).Status, events.StatusFailed)
			expect(t, "run status", b.status(runID), store.RunFailed)
			expect(t, "the step after the gate", len(b.stub.CallsTo(workertest.EndpointExecute, "second")), 0)
		})
	}
}

// @obligation AC-41
func TestACaseVariantConditionKeyFailsTheApprovalAndSendsNothing(t *testing.T) {
	for _, body := range []string{`{"RESULT":false}`, `{"Result":false}`, `{"result":null,"RESULT":false}`} {
		t.Run(body, func(t *testing.T) {
			b, _ := overHTTP(t)
			b.stub.On(askPath, workertest.Script{Condition: answersCondition(body)})
			scriptBoundWrite(b)
			runID := b.runToRest(planOf(t, failingAsk+`}`, loneWrite), nil)
			expect(t, "approval", b.stepResult(runID, askPath).Status, events.StatusFailed)
			expect(t, "approval.skipped events", len(named(b.events(runID), events.NameApprovalSkipped)), 0)
			expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
			expect(t, "run status", b.status(runID), store.RunFailed)
		})
	}
}

// @obligation AC-41
func TestATrueBesideACaseVariantFalseAsksThePeople(t *testing.T) {
	b, _ := overHTTP(t)
	b.stub.On(askPath, workertest.Script{Condition: answersCondition(`{"result":true,"RESULT":false}`)})
	scriptBoundWrite(b)
	runID := b.runToRest(planOf(t, failingAsk+`}`, loneWrite), nil)
	found := b.events(runID)
	expect(t, "approval.skipped events", len(named(found, events.NameApprovalSkipped)), 0)
	expect(t, "approval.requested events", len(named(found, events.NameApprovalRequested)), 1)
	expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
	expect(t, "run status", b.status(runID), store.RunWaiting)
}
