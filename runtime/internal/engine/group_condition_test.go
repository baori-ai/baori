package engine_test

import (
	"context"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	subPath   = "sub"
	readsA    = `,"condition":{"reads":["a"]}`
	seqOpen   = `{"id":"sub","kind":"sequence"`
	innerSeq  = `{"id":"g","kind":"sequence"` + readsA + `,"steps":[` + plainGate + `]}`
	innerPath = "sub.g"
)

// gateHolders are the groups with a condition of their own that hold a gate somewhere inside, each at the path sub.
func gateHolders() []struct{ name, step string } {
	deep := `{"id":"deep","kind":"sequence","steps":[` + subAgent(`}`, plainGate) + `]}`
	backed := `{"id":"first","kind":"code","orUse":` + plainGate + `}`
	return []struct{ name, step string }{
		{"an optional sub-agent", subAgent(readsA+carriesOn, plainGate)},
		{"an orContinue sub-agent", subAgent(readsA+continuesOn, plainGate)},
		{"a sub-agent with otherwise stop", subAgent(readsA+`,"otherwise":{"action":"stop"}}`, plainGate)},
		{"a sub-agent with a fallback", subAgent(readsA+`,"orUse":{"id":"backup","kind":"code"}}`, plainGate)},
		{"an optional sequence", seqOpen + readsA + `,"optional":true,"steps":[` + plainGate + `]}`},
		{"an optional parallel", `{"id":"sub","kind":"parallel"` + readsA + `,"optional":true,"steps":[` + plainGate + `]}`},
		{"a gate deep down", seqOpen + readsA + `,"optional":true,"steps":[` + deep + `]}`},
		{"a gate as a child's fallback", seqOpen + readsA + `,"optional":true,"steps":[` + backed + `]}`},
	}
}

func gateAskedTimes(b *bench, path string) int {
	return len(b.stub.CallsTo(workertest.EndpointCondition, path))
}

// @obligation AC-48
func TestAGroupHoldingAGateWithAnUnreadableConditionFailsTheRun(t *testing.T) {
	for _, holder := range gateHolders() {
		for _, answer := range unreadableGateAnswers() {
			t.Run(holder.name+" "+answer.name, func(t *testing.T) {
				b, _ := overHTTP(t)
				b.stub.On(subPath, workertest.Script{Condition: conditionFails(answer.failure)})
				runID := b.runToRest(planOf(t, holder.step, loneWrite), nil)
				expect(t, "group", b.stepResult(runID, subPath).Status, events.StatusFailed)
				expect(t, "times the gate was asked", gateAskedTimes(b, innerGate), 0)
				expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
				expect(t, "run status", b.status(runID), store.RunFailed)
				b.expectValidStream(runID)
			})
		}
	}
}

// @obligation AC-48
func TestAGroupInsideACarryingSubAgentStillFailsTheRun(t *testing.T) {
	endings := map[string]string{"an optional one": carriesOn, "an orContinue one": continuesOn}
	for name, ending := range endings {
		t.Run(name, func(t *testing.T) {
			b, _ := overHTTP(t)
			b.stub.On(innerPath, workertest.Script{Condition: answersCondition(`{}`)})
			runID := b.runToRest(planOf(t, subAgent(ending, innerSeq), loneWrite), nil)
			expect(t, "times the gate was asked", gateAskedTimes(b, "sub.g.check"), 0)
			expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
			expect(t, "run status", b.status(runID), store.RunFailed)
		})
	}
}

// @obligation AC-48
func TestAClearFalseOnAGroupHoldingAGateStillSkipsTheGroup(t *testing.T) {
	b, _ := overHTTP(t)
	b.stub.On(subPath, workertest.Script{Condition: answersCondition(`{"result":false}`)})
	runID := b.runToRest(planOf(t, subAgent(readsA+carriesOn, plainGate), loneWrite), nil)
	expect(t, "group", b.stepResult(runID, subPath).Status, events.StatusSkipped)
	expect(t, "times the gate was asked", gateAskedTimes(b, innerGate), 0)
	expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 1)
	expect(t, "run status", b.status(runID), store.RunCompleted)
}

// @obligation AC-48
func TestAFailureOfAGroupConditionClearedByARetryStillRunsTheGate(t *testing.T) {
	b, _ := overHTTP(t)
	tries := 0
	b.stub.On(subPath, workertest.Script{
		Condition: func(wire.ConditionRequest) (wire.ConditionResponse, error) {
			tries++
			if tries == 1 {
				return wire.ConditionResponse{}, &wire.CallError{Message: brokenMessage, Retryable: true}
			}
			return wire.ConditionResponse{Result: true}, nil
		},
	})
	retried := readsA + `,"retry":{"tries":2},"optional":true}`
	runID := b.runToRest(planOf(t, subAgent(retried, plainGate), loneWrite), nil)
	expect(t, "times the gate was asked", gateAskedTimes(b, innerGate), 1)
	expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 1)
	expect(t, "run status", b.status(runID), store.RunCompleted)
}

// @obligation AC-48
func TestAGroupWithNoGateAndAnUnreadableConditionStillCarriesOn(t *testing.T) {
	b, _ := overHTTP(t)
	b.stub.On(subPath, workertest.Script{Condition: answersCondition(`{}`)})
	runID := b.runToRest(planOf(t, subAgent(readsA+carriesOn, failingInner), loneWrite), nil)
	expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 1)
	expect(t, "run status", b.status(runID), store.RunCompleted)
}

// @obligation AC-48
func TestAGateInAGroupsOwnFallbackIsStillAsked(t *testing.T) {
	b, _ := overHTTP(t)
	b.stub.On(subPath, workertest.Script{Condition: answersCondition(`{}`)})
	group := seqOpen + readsA + `,"steps":[` + failingInner + `],"orUse":` + plainGate + `}`
	runID := b.runToRest(planOf(t, group, loneWrite), nil)
	expect(t, "times the gate was asked", gateAskedTimes(b, innerGate), 1)
	expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 1)
	expect(t, "run status", b.status(runID), store.RunCompleted)
}

// @obligation AC-48
func TestAGateBehindASkippedStepInAHealthySequenceIsUnchanged(t *testing.T) {
	cases := []struct {
		name   string
		answer string
		sends  int
		status string
	}{
		{"it passes", `{"result":true}`, 1, store.RunCompleted},
		{"it stops", `{"result":false}`, 0, store.RunStopped},
	}
	skipped := `{"id":"first","kind":"code"` + readsA + `}`
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b, _ := overHTTP(t)
			b.stub.On("sub.first", workertest.Script{Condition: answersCondition(`{"result":false}`)})
			b.stub.On(innerGate, workertest.Script{Condition: answersCondition(tc.answer)})
			group := seqOpen + `,"optional":true,"steps":[` + skipped + `,` + plainGate + `]}`
			runID := b.runToRest(planOf(t, group, loneWrite), nil)
			expect(t, "skipped step", b.stepResult(runID, "sub.first").Status, events.StatusSkipped)
			expect(t, "times the gate was asked", gateAskedTimes(b, innerGate), 1)
			expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), tc.sends)
			expect(t, "run status", b.status(runID), tc.status)
		})
	}
}

// @obligation AC-48
func TestAGroupConditionFailureSurvivesAPauseOfTheRun(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		sent := make(chan struct{})
		b.stub.On("g.sub", workertest.Script{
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
		group := `{"id":"g","kind":"parallel","steps":[` + subAgent(readsA+carriesOn, plainGate) + `,` + loneWrite + `]}`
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
