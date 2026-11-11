package engine_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const outputPlan = `{"plan":1,"agent":"demo","version":"1.0.0",` +
	`"output":{"type":"object","properties":{"total":{"type":"number"}},"required":["total"]},"steps":[]}`

func answering(value any) workertest.Script {
	return workertest.Script{Output: func(wire.OutputRequest) (wire.OutputResponse, error) {
		return wire.OutputResponse{Output: value}, nil
	}}
}

func TestAC18AnOutputTheSchemaRefusesEndsTheRunFailedWithTheFieldPathOnly(t *testing.T) {
	b := newBench(t)
	defer b.engine.Close()
	b.stub.On("", answering(map[string]any{"total": "hostile-value"}))
	runID := b.runToRest(decodePlan(t, outputPlan), nil)
	expect(t, "status", b.status(runID), store.RunFailed)
	last := lastEvent(t, b.events(runID))
	if last.Type != events.TypeRunError || last.Code != "output_invalid" || !strings.Contains(last.Message, "/total") {
		t.Fatalf("got %+v, want output_invalid naming /total", last)
	}
	if strings.Contains(asText(t, b.events(runID)), "hostile-value") {
		t.Error("the stream holds the refused output")
	}
}

func TestAnOutputTheSchemaAcceptsIsRecordedAndCheckedWithTheSameCompiledSchema(t *testing.T) {
	b := newBench(t)
	defer b.engine.Close()
	b.stub.On("", answering(map[string]any{"total": 3}))
	for range 2 {
		runID := b.runToRest(decodePlan(t, outputPlan), nil)
		expect(t, "status", b.status(runID), store.RunCompleted)
	}
}

func TestAnInputSchemaTheGuardCannotCompileRefusesTheStart(t *testing.T) {
	b := newBench(t)
	defer b.engine.Close()
	p := decodePlan(t, `{"plan":1,"agent":"demo","version":"1.0.0","input":{"type":7},"steps":[]}`)
	if _, err := b.engine.Start(engine.StartRequest{Plan: p, Input: map[string]any{}}); !errors.Is(err, engine.ErrInput) {
		t.Errorf("got %v, want ErrInput", err)
	}
}

func TestAC18ANullOutputAgainstASchemaThatRequiresAFieldEndsTheRunFailedAndStoresNothing(t *testing.T) {
	b := newBench(t)
	defer b.engine.Close()
	b.stub.On("", answering(nil))
	runID := b.runToRest(decodePlan(t, outputPlan), nil)
	expect(t, "status", b.status(runID), store.RunFailed)
	last := lastEvent(t, b.events(runID))
	if last.Type != events.TypeRunError || last.Code != "output_invalid" {
		t.Fatalf("got %+v, want output_invalid", last)
	}
	if !strings.Contains(last.Message, "the value is not of type object") {
		t.Errorf("got %q, want the sentence to name the top of the output", last.Message)
	}
	for _, event := range b.events(runID) {
		if event.Type == events.TypeRunFinished {
			t.Errorf("got %+v, want no run.finished for a held back output", event)
		}
	}
}

func TestANullOutputFromAnAgentWithNoOutputSchemaCompletesTheRun(t *testing.T) {
	b := newBench(t)
	defer b.engine.Close()
	b.stub.On("", answering(nil))
	runID := b.runToRest(decodePlan(t, `{"plan":1,"agent":"demo","version":"1.0.0","steps":[]}`), nil)
	expect(t, "status", b.status(runID), store.RunCompleted)
}
