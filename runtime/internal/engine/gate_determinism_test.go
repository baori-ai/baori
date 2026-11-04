package engine_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	firstPathInGroup = "g.first"
	heldGatePath     = "g.check"
	failingRead      = `{"id":"boom","kind":"tool","tool":"look","access":"read"}`
	failingPath      = "g.boom"
)

// awaitFinished blocks until a step has finished in the store. The hub wakes it, so it never sleeps.
func awaitFinished(b *bench, runID, path string) {
	b.t.Helper()
	wake, leave := b.hub.Subscribe(runID)
	defer leave()
	for {
		for _, event := range b.events(runID) {
			if event.Type == events.TypeStepFinished && event.StepName == path {
				return
			}
		}
		<-wake
	}
}

// heldGroup is a gate and a failing read inside an optional group, each answer held until the test lets it go.
type heldGroup struct {
	gate chan struct{}
	read chan struct{}
}

func holdGroup(b *bench, answer bool) heldGroup {
	held := heldGroup{gate: make(chan struct{}), read: make(chan struct{})}
	b.stub.On(heldGatePath, workertest.Script{
		Condition: func(wire.ConditionRequest) (wire.ConditionResponse, error) {
			<-held.gate
			return wire.ConditionResponse{Result: answer}, nil
		},
	})
	b.stub.On(failingPath, workertest.Script{
		Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			<-held.read
			return wire.ExecuteResponse{}, &wire.CallError{Message: brokenMessage}
		},
	})
	return held
}

// gateFirst and failureFirst are the two orders the children can finish in.
func gateFirst(b *bench, runID string, held heldGroup) {
	close(held.gate)
	awaitFinished(b, runID, heldGatePath)
	close(held.read)
}

func failureFirst(b *bench, runID string, held heldGroup) {
	close(held.read)
	awaitFinished(b, runID, failingPath)
	close(held.gate)
}

func TestAGatesOutcomeInAnOptionalGroupDoesNotDependOnTiming(t *testing.T) {
	answers := []struct {
		answer bool
		status string
		gate   string
		sends  int
	}{
		{true, store.RunCompleted, events.StatusDone, 1},
		{false, store.RunStopped, events.StatusStopped, 0},
	}
	orders := map[string]func(*bench, string, heldGroup){"gate first": gateFirst, "failure first": failureFirst}
	for _, tc := range answers {
		for name, order := range orders {
			t.Run(fmt.Sprintf("%v with the %s", tc.answer, name), func(t *testing.T) {
				b, _ := overHTTP(t)
				held := holdGroup(b, tc.answer)
				group := `{"id":"g","kind":"parallel","optional":true,"steps":[` + plainGate + `,` + failingRead + `]}`
				runID := b.start(planOf(t, group, loneWrite), nil)
				order(b, runID, held)
				b.engine.Wait()
				expect(t, "gate outcome", b.stepResult(runID, heldGatePath).Status, tc.gate)
				expect(t, "run status", b.status(runID), tc.status)
				expect(t, "sends after the group", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), tc.sends)
			})
		}
	}
}

func TestAGateNeverReachedBehindAFailedStepFailsTheRun(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On("sub.boom", alwaysFails())
		runID := b.runToRest(planOf(t, subAgent(carriesOn, failingRead+`,`+plainGate), loneWrite), nil)
		expect(t, "gate asked", len(b.stub.CallsTo(workertest.EndpointCondition, innerGate)), 0)
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
		expect(t, "run status", b.status(runID), store.RunFailed)
	})
}

func TestAGateOnlyInAFallbackIsNotCutOffBySiblingFailure(t *testing.T) {
	b, _ := overHTTP(t)
	release := make(chan struct{})
	b.stub.On("g.first", workertest.Script{
		Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			<-release
			return wire.ExecuteResponse{}, &wire.CallError{Message: brokenMessage}
		},
	})
	b.stub.On(failingPath, alwaysFails())
	withFallback := `{"id":"first","kind":"code","orUse":` + plainGate + `}`
	group := `{"id":"g","kind":"parallel","optional":true,"steps":[` + withFallback + `,` + failingRead + `]}`
	runID := b.start(planOf(t, group, loneWrite), nil)
	awaitFinished(b, runID, failingPath)
	close(release)
	b.engine.Wait()
	expect(t, "gate outcome", b.stepResult(runID, "g.first.check").Status, events.StatusDone)
	expect(t, "run status", b.status(runID), store.RunCompleted)
	expect(t, "sends after the group", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 1)
}

func TestAGateSparedTheGroupsCancelStillStopsOnTheRunsOwnCancel(t *testing.T) {
	b, _ := overHTTP(t)
	asked := make(chan struct{})
	release := make(chan struct{})
	defer close(release)
	b.stub.On(heldGatePath, workertest.Script{
		Condition: func(wire.ConditionRequest) (wire.ConditionResponse, error) {
			close(asked)
			<-release
			return wire.ConditionResponse{Result: true}, nil
		},
	})
	b.stub.On(failingPath, alwaysFails())
	group := `{"id":"g","kind":"parallel","optional":true,"steps":[` + plainGate + `,` + failingRead + `]}`
	runID := b.start(planOf(t, group, loneWrite), nil)
	<-asked
	awaitFinished(b, runID, failingPath)
	b.engine.Close()
	expect(t, "gate outcome", b.stepResult(runID, heldGatePath).Status, events.StatusFailed)
	expect(t, "run status", b.status(runID), store.RunFailed)
	expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
}

func TestAGateThatGivesNoAnswerBehindAFailedSiblingFailsTheRun(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On(heldGatePath, workertest.Script{Condition: conditionFails(wire.ErrNoAnswer)})
		b.stub.On(failingPath, alwaysFails())
		group := `{"id":"g","kind":"parallel","optional":true,"steps":[` + plainGate + `,` + failingRead + `]}`
		runID := b.runToRest(planOf(t, group, loneWrite), nil)
		expect(t, "run status", b.status(runID), store.RunFailed)
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
	})
}

func TestTheFirstOtherEndingInPlanOrderNamesTheGroupsFailure(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On(firstPathInGroup, workertest.Script{
			Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
				synctest.Wait()
				return wire.ExecuteResponse{}, &wire.CallError{Message: "the first in plan order"}
			},
		})
		b.stub.On(failingPath, alwaysFails())
		group := `{"id":"g","kind":"parallel","steps":[` + codeA + `,` + failingRead + `]}`
		runID := b.runToRest(planOf(t, group), nil)
		got := b.stepResult(runID, "g")
		if !strings.Contains(got.Error, "the first in plan order") {
			t.Errorf("got %q, want the first child in plan order", got.Error)
		}
	})
}

func TestAGateThatDoesNotCountBehindAFailedStepLeavesTheRunCarryingOn(t *testing.T) {
	skipped := `{"id":"skip","kind":"sequence","condition":{"reads":["a"]},"steps":[` + plainGate + `]}`
	unused := `{"id":"fine","kind":"code","orUse":` + plainGate + `}`
	cases := []struct {
		name  string
		steps string
	}{
		{"a gate under a skipped step", skipped + `,` + failingRead},
		{"a gate only in a fallback with no reason to run", unused + `,` + failingRead},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				t := b.t
				b.stub.On("sub.skip", workertest.Script{Condition: conditionFalse()})
				b.stub.On("sub.boom", alwaysFails())
				runID := b.runToRest(planOf(t, subAgent(carriesOn, tc.steps), loneWrite), nil)
				expect(t, "run status", b.status(runID), store.RunCompleted)
				expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 1)
			})
		})
	}
}

func TestAGateInAFallbackThatRanAndFailedBeforeItFailsTheRun(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		fallback := `{"id":"backup","kind":"sequence","steps":[` + failingRead + `,` + plainGate + `]}`
		first := `{"id":"first","kind":"code","orUse":` + fallback + `}`
		b.stub.On("sub.first", alwaysFails())
		b.stub.On("sub.first.backup.boom", alwaysFails())
		runID := b.runToRest(planOf(t, subAgent(carriesOn, first), loneWrite), nil)
		expect(t, "run status", b.status(runID), store.RunFailed)
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
	})
}
