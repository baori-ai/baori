package engine_test

import (
	"context"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	orderStep    = `{"id":"order","kind":"tool","tool":"lookup-order","access":"read"}`
	customerStep = `{"id":"customer","kind":"tool","tool":"lookup-customer","access":"read","optional":true}`
	requiredStep = `{"id":"customer","kind":"tool","tool":"lookup-customer","access":"read"}`
	afterStep    = `{"id":"after","kind":"code"}`
)

func lookups(children ...string) string {
	body := children[0]
	for _, child := range children[1:] {
		body += "," + child
	}
	return `{"id":"lookups","kind":"parallel","steps":[` + body + `]}`
}

func alwaysFails() workertest.Script {
	return workertest.Script{
		Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			return wire.ExecuteResponse{}, &wire.CallError{Message: "the shop is down"}
		},
	}
}

// @obligation AC-3
func TestAnOptionalChildsFailureLeavesItsKeyNullAndTheRunContinues(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On("lookups.order", outputs(map[string]any{totalKey: 140.0}))
		b.stub.On("lookups.customer", alwaysFails())
		runID := b.runToRest(planOf(t, lookups(orderStep, customerStep), afterStep), nil)
		if got := b.status(runID); got != store.RunCompleted {
			t.Errorf("status: got %s, want completed", got)
		}
		calls := b.stub.CallsTo(workertest.EndpointExecute, "after")
		if len(calls) != 1 {
			t.Fatalf("got %d calls after the group, want 1", len(calls))
		}
		var req wire.ExecuteRequest
		decodeRaw(t, calls[0].Raw, &req)
		value, present := req.Context["customer"]
		if !present || value != nil {
			t.Errorf("customer: got %v (present %v), want null in the context", value, present)
		}
		if req.Context["order"] == nil {
			t.Errorf("order is missing from the context")
		}
		b.expectValidStream(runID)
	})
}

// @obligation AC-3
func TestARequiredChildsFailureCancelsItsSiblingAndFailsTheGroup(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		sibling := make(chan struct{})
		cancelled := false
		b.stub.On("lookups.order", workertest.Script{
			Execute: func(ctx context.Context, _ wire.ExecuteRequest) (wire.ExecuteResponse, error) {
				close(sibling)
				<-ctx.Done()
				cancelled = true
				return wire.ExecuteResponse{}, wire.ErrNoAnswer
			},
		})
		b.stub.On("lookups.customer", workertest.Script{
			Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
				<-sibling
				return wire.ExecuteResponse{}, &wire.CallError{Message: "the shop is down"}
			},
		})
		runID := b.runToRest(planOf(t, lookups(orderStep, requiredStep), afterStep), nil)
		if !cancelled {
			t.Errorf("the sibling was not cancelled")
		}
		found := b.events(runID)
		if got := finishedStatus(t, found, "lookups"); got != events.StatusFailed {
			t.Errorf("group status: got %s, want failed", got)
		}
		if got := len(b.stub.CallsTo(workertest.EndpointExecute, "after")); got != 0 {
			t.Errorf("the step after the group ran %d times", got)
		}
		if got := lastEvent(t, found); got.Type != events.TypeRunError || got.Code != toolFailed {
			t.Errorf("run ending: got %s %s, want RUN_ERROR tool_failed", got.Type, got.Code)
		}
		b.expectValidStream(runID)
	})
}

const fraudAgent = `{"id":"fraud","kind":"agent","agent":"fraud-check","plan":{"plan":1,"agent":"fraud-check",` +
	`"version":"1.0.0","output":{"type":"object"},"steps":[` +
	`{"id":"history","kind":"tool","tool":"recent-refunds","access":"read"},{"id":"verdict","kind":"code"}]}}`

func TestSubAgentStepsCarryThePathPrefixAndAContextOfTheirOwn(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On("fraud", workertest.Script{
			Map: func(wire.MapRequest) (wire.MapResponse, error) {
				return wire.MapResponse{Input: map[string]any{customerKey: customerID}}, nil
			},
			Output: func(wire.OutputRequest) (wire.OutputResponse, error) {
				return wire.OutputResponse{Output: map[string]any{"ok": true}}, nil
			},
		})
		b.stub.On("fraud.history", outputs(map[string]any{"count": 0.0}))
		runID := b.runToRest(planOf(t, afterStepNamed("before"), fraudAgent), nil)
		found := b.events(runID)
		want := []string{"before", "fraud", "fraud.history", "fraud.verdict"}
		if got := startedPaths(found); !slices.Equal(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
		if len(named(found, events.NameAgentStarted)) != 1 || len(named(found, events.NameAgentFinished)) != 1 {
			t.Errorf("want one agent.started and one agent.finished")
		}
		var req wire.ExecuteRequest
		decodeRaw(t, b.stub.CallsTo(workertest.EndpointExecute, "fraud.verdict")[0].Raw, &req)
		if _, sees := req.Context["before"]; sees {
			t.Errorf("a sub-agent step sees the parent's context: %v", req.Context)
		}
		if req.Context["history"] == nil {
			t.Errorf("a sub-agent step does not see its sibling: %v", req.Context)
		}
		output, ok := b.stepResult(runID, "fraud").Output.(map[string]any)
		if !ok || output["ok"] != true {
			t.Errorf("the agent step's output: got %v", output)
		}
		b.expectValidStream(runID)
	})
}

func afterStepNamed(id string) string {
	return `{"id":"` + id + `","kind":"code"}`
}

func TestASubAgentThatFailsFailsTheRun(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On("fraud.history", alwaysFails())
		runID := b.runToRest(planOf(t, fraudAgent), nil)
		found := b.events(runID)
		finished := named(found, events.NameAgentFinished)
		if len(finished) != 1 || finished[0].Value["outcome"] != events.OutcomeFailed {
			t.Errorf("got %+v, want agent.finished with a failed outcome", finished)
		}
		if got := lastEvent(t, found); got.Type != events.TypeRunError || got.Code != toolFailed {
			t.Errorf("run ending: got %s %s, want RUN_ERROR tool_failed", got.Type, got.Code)
		}
	})
}

func TestAGateInsideASubAgentStopsTheRunAndNamesTheGate(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		p := `{"id":"fraud","kind":"agent","agent":"fraud-check","plan":{"plan":1,"agent":"fraud-check","version":"1.0.0",` +
			`"steps":[` + gateStep + `]}}`
		b.stub.On("fraud.check", workertest.Script{
			Condition: func(wire.ConditionRequest) (wire.ConditionResponse, error) { return wire.ConditionResponse{}, nil },
		})
		runID := b.runToRest(planOf(t, p, afterStep), nil)
		found := b.events(runID)
		last := lastEvent(t, found)
		if last.Outcome != events.OutcomeStopped || last.StoppedBy.Path != "fraud.check" {
			t.Errorf("got %+v, want a run stopped by fraud.check", last)
		}
		finished := named(found, events.NameAgentFinished)
		if len(finished) != 1 || finished[0].Value["outcome"] != events.OutcomeStopped {
			t.Errorf("got %+v, want agent.finished with a stopped outcome", finished)
		}
		b.expectValidStream(runID)
	})
}

func TestParallelChildrenStartTogether(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		both := make(chan struct{})
		b.stub.On("lookups.order", workertest.Script{
			Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
				<-both
				return wire.ExecuteResponse{}, nil
			},
		})
		runID := b.start(planOf(t, lookups(orderStep, requiredStep)), nil)
		synctest.Wait()
		if got := len(b.stub.CallsTo(workertest.EndpointExecute, "lookups.customer")); got != 1 {
			t.Errorf("the second child waited for the first: got %d calls", got)
		}
		close(both)
		b.engine.Wait()
		if got := b.status(runID); got != store.RunCompleted {
			t.Errorf("status: got %s, want completed", got)
		}
	})
}
