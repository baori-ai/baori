package engine_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	plainGate    = checkedGate + `}`
	innerGate    = "sub.check"
	subOpen      = `{"id":"sub","kind":"agent","agent":"sub","plan":{"plan":1,"agent":"sub","version":"1.0.0","steps":[`
	carriesOn    = `,"optional":true}`
	continuesOn  = `,"otherwise":{"action":"continue"}}`
	failingInner = `{"id":"first","kind":"code"}`
)

func subAgent(ending, steps string) string {
	return subOpen + steps + `]}` + ending
}

// carriers are the places that let a failed step's plan carry on, each holding the gate at sub.check.
func carriers() []struct{ name, step string } {
	return []struct{ name, step string }{
		{"an optional sub-agent", subAgent(carriesOn, plainGate)},
		{"an orContinue sub-agent", subAgent(continuesOn, plainGate)},
		{"a sub-agent with otherwise stop", subAgent(`,"otherwise":{"action":"stop"}}`, plainGate)},
		{"a sub-agent with a fallback", subAgent(`,"orUse":{"id":"backup","kind":"code"}}`, plainGate)},
		{"an optional sequence", `{"id":"sub","kind":"sequence","optional":true,"steps":[` + plainGate + `]}`},
		{"an optional parallel", `{"id":"sub","kind":"parallel","optional":true,"steps":[` + plainGate + `]}`},
	}
}

func unreadableGateAnswers() []struct {
	name    string
	failure error
} {
	return []struct {
		name    string
		failure error
	}{
		{"no result", &workertest.RawAnswer{Status: http.StatusOK, Body: `{}`}},
		{"a case variant", &workertest.RawAnswer{Status: http.StatusOK, Body: `{"RESULT":true}`}},
		{"a null answer", &workertest.RawAnswer{Status: http.StatusOK, Body: nullBody}},
		{"the worker refused", &wire.CallError{Message: brokenMessage}},
		{"a server error", &workertest.RawAnswer{Status: http.StatusInternalServerError, Body: garbledBody}},
		{"the line went dead", wire.ErrNoAnswer},
	}
}

func conditionFails(failure error) func(wire.ConditionRequest) (wire.ConditionResponse, error) {
	return func(wire.ConditionRequest) (wire.ConditionResponse, error) {
		return wire.ConditionResponse{}, failure
	}
}

// @obligation AC-43
func TestAGateThatCannotBeEvaluatedFailsTheRunWhereverItSits(t *testing.T) {
	for _, carrier := range carriers() {
		for _, answer := range unreadableGateAnswers() {
			t.Run(carrier.name+" "+answer.name, func(t *testing.T) {
				b, _ := overHTTP(t)
				b.stub.On(innerGate, workertest.Script{Condition: conditionFails(answer.failure)})
				runID := b.runToRest(planOf(t, carrier.step, loneWrite), nil)
				expect(t, "gate", b.stepResult(runID, innerGate).Status, events.StatusFailed)
				expect(t, "group", b.stepResult(runID, "sub").Status, events.StatusFailed)
				expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
				expect(t, "run status", b.status(runID), store.RunFailed)
				expect(t, "gate.stopped events", len(named(b.events(runID), events.NameGateStopped)), 0)
				b.expectValidStream(runID)
			})
		}
	}
}

// @obligation AC-43
func TestAGateInASubAgentInsideAnotherFailsTheRun(t *testing.T) {
	b, _ := overHTTP(t)
	inner := `{"id":"inner","kind":"agent","agent":"inner","optional":true,"plan":{"plan":1,"agent":"inner",` +
		`"version":"1.0.0","steps":[` + plainGate + `]}}`
	b.stub.On("sub.inner.check", workertest.Script{Condition: answersCondition(`{}`)})
	runID := b.runToRest(planOf(t, subAgent(continuesOn, inner), loneWrite), nil)
	expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
	expect(t, "run status", b.status(runID), store.RunFailed)
}

// @obligation AC-43
func TestAClearFalseInAnOptionalSubAgentStillStopsTheRun(t *testing.T) {
	b, _ := overHTTP(t)
	b.stub.On(innerGate, workertest.Script{Condition: answersCondition(`{"result":false}`)})
	runID := b.runToRest(planOf(t, subAgent(carriesOn, plainGate), loneWrite), nil)
	expect(t, "gate", b.stepResult(runID, innerGate).Status, events.StatusStopped)
	expect(t, "gate.stopped events", len(named(b.events(runID), events.NameGateStopped)), 1)
	expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
	expect(t, "run status", b.status(runID), store.RunStopped)
}

// @obligation AC-43
func TestAGateFailureClearedByARetryStillPasses(t *testing.T) {
	b, _ := overHTTP(t)
	tries := 0
	b.stub.On(innerGate, workertest.Script{
		Condition: func(wire.ConditionRequest) (wire.ConditionResponse, error) {
			tries++
			if tries == 1 {
				return wire.ConditionResponse{}, &workertest.RawAnswer{Status: http.StatusOK, Body: `{}`}
			}
			return wire.ConditionResponse{Result: true}, nil
		},
	})
	gate := `{"id":"check","kind":"gate","condition":{"reads":["a"]},"retry":{"tries":2}}`
	runID := b.runToRest(planOf(t, subAgent(carriesOn, gate), loneWrite), nil)
	expect(t, "gate", b.stepResult(runID, innerGate).Status, events.StatusDone)
	expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 1)
	expect(t, "run status", b.status(runID), store.RunCompleted)
}

// @obligation AC-43
func TestAnOptionalSubAgentThatFailsOtherwiseStillCarriesOn(t *testing.T) {
	b, _ := overHTTP(t)
	b.stub.On("sub.first", workertest.Script{Execute: alwaysFailsWith(&wire.CallError{Message: brokenMessage})})
	runID := b.runToRest(planOf(t, subAgent(carriesOn, failingInner), loneWrite), nil)
	expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 1)
	expect(t, "run status", b.status(runID), store.RunCompleted)
}

// @obligation AC-43
func TestAGateFailureAfterASiblingFailedStillFailsTheRun(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On("sub.first", workertest.Script{Execute: alwaysFailsWith(&wire.CallError{Message: brokenMessage})})
		b.stub.On(innerGate, workertest.Script{
			Condition: func(wire.ConditionRequest) (wire.ConditionResponse, error) {
				time.Sleep(time.Second)
				return wire.ConditionResponse{}, &wire.CallError{Message: brokenMessage}
			},
		})
		group := `{"id":"sub","kind":"parallel","optional":true,"steps":[` + failingInner + `,` + plainGate + `]}`
		runID := b.runToRest(planOf(t, group, loneWrite), nil)
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
		expect(t, "run status", b.status(runID), store.RunFailed)
	})
}

// @obligation AC-43
func TestAClearFalseStillStopsAParallelWhoseSiblingGateIsCutOff(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		first := `{"id":"first","kind":"gate","condition":{"reads":["a"]}}`
		b.stub.On("sub.first", workertest.Script{
			Condition: func(wire.ConditionRequest) (wire.ConditionResponse, error) {
				return wire.ConditionResponse{Result: false}, nil
			},
		})
		b.stub.On(innerGate, workertest.Script{
			Condition: func(wire.ConditionRequest) (wire.ConditionResponse, error) {
				time.Sleep(time.Second)
				return wire.ConditionResponse{}, wire.ErrNoAnswer
			},
		})
		group := `{"id":"sub","kind":"parallel","optional":true,"steps":[` + first + `,` + plainGate + `]}`
		runID := b.runToRest(planOf(t, group, loneWrite), nil)
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
		expect(t, "run status", b.status(runID), store.RunStopped)
	})
}

// @obligation AC-43
func TestAGateFailureSurvivesAPauseOfTheRun(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		sent := make(chan struct{})
		b.stub.On("g.sub.check", workertest.Script{
			Condition: func(wire.ConditionRequest) (wire.ConditionResponse, error) {
				<-sent
				return wire.ConditionResponse{}, &wire.CallError{Message: brokenMessage}
			},
		})
		b.stub.On("g.refund", workertest.Script{
			Execute: func(ctx context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
				close(sent)
				return noAnswer(ctx, req)
			},
		})
		group := `{"id":"g","kind":"parallel","steps":[` + subAgent(carriesOn, plainGate) + `,` + loneWrite + `]}`
		runID := b.runToRest(planOf(t, group, afterStep), nil)
		expect(t, "status", b.status(runID), store.RunParked)
		settled := engine.Settlement{OperationID: parkedOperation(b), Happened: true, By: personName}
		if _, err := b.engine.Settle(runID, settled); err != nil {
			t.Fatalf("settle: %v", err)
		}
		b.engine.Wait()
		expect(t, "next step", len(b.stub.CallsTo(workertest.EndpointExecute, "after")), 0)
		expect(t, "run status", b.status(runID), store.RunFailed)
	})
}

// @obligation AC-39
func TestAMalformedConditionAnswerOnAnApprovalThatStopsStopsTheRun(t *testing.T) {
	for _, body := range malformedConditions() {
		t.Run(body, func(t *testing.T) {
			b, _ := overHTTP(t)
			b.stub.On(askPath, workertest.Script{Condition: answersCondition(body)})
			scriptBoundWrite(b)
			runID := b.runToRest(planOf(t, failingAsk+`,"otherwise":{"action":"stop"}}`, loneWrite), nil)
			expect(t, "approval", b.stepResult(runID, askPath).Status, events.StatusFailed)
			expect(t, "approval.skipped events", len(named(b.events(runID), events.NameApprovalSkipped)), 0)
			expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
			expect(t, "run status", b.status(runID), store.RunStopped)
			b.expectValidStream(runID)
		})
	}
}
