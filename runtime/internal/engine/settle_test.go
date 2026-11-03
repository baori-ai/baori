package engine_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const parkingStep = `{"id":"order","kind":"code"}`

const parkingWrite = `{"id":"refund","kind":"tool","tool":"issue-refund","access":"write","unique":["order.id"],` +
	`"orUse":{"id":"manualRefund","kind":"tool","tool":"manual-refund","access":"write"}}`

func parkARun(b *bench) string {
	b.t.Helper()
	b.stub.On("order", outputs(map[string]any{"id": "1042"}))
	executeScript(b, "1042", noAnswer)
	runID := b.runToRest(planOf(b.t, parkingStep, parkingWrite, afterStep), nil)
	expect(b.t, "status", b.status(runID), store.RunParked)
	return runID
}

func TestParkedListsTheFactsAPersonNeeds(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		runID := parkARun(b)
		parked, err := b.engine.Parked()
		if err != nil {
			t.Fatalf("parked: %v", err)
		}
		if len(parked) != 1 {
			t.Fatalf("got %d parked writes, want 1", len(parked))
		}
		got := parked[0]
		expect(t, "run", got.RunID, runID)
		expect(t, "step", got.Step, refundPath)
		expect(t, "tool", got.Tool, "issue-refund")
		expect(t, "operation", got.OperationID, b.stub.CallsTo(workertest.EndpointExecute, refundPath)[0].OperationID)
		expect(t, "key", strings.Join(got.Key, ","), "order.id=1042")
		if !strings.Contains(got.Unknown, "took effect") {
			t.Errorf("got %q, want it to say what is unknown", got.Unknown)
		}
	})
}

func TestAPersonSayingTheWriteHappenedCarriesTheRunOn(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		runID := parkARun(b)
		op, err := b.engine.Settle(runID, engine.Settlement{Happened: true, By: personName})
		if err != nil {
			t.Fatalf("settle: %v", err)
		}
		b.engine.Wait()
		expect(t, "status", b.status(runID), store.RunCompleted)
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 1)
		expect(t, "next step", len(b.stub.CallsTo(workertest.EndpointExecute, "after")), 1)
		reconciled := named(b.events(runID), events.NameWriteReconciled)
		if len(reconciled) != 1 || reconciled[0].By != personName || reconciled[0].Value["resolvedBy"] != "person" {
			t.Errorf("got %+v, want write.reconciled by sara", reconciled)
		}
		expect(t, "the operation", reconciled[0].Value["operationId"], any(op.ID))
		unresolved, _ := b.store.Unresolved(runID)
		expect(t, "unresolved", len(unresolved), 0)
		parked, _ := b.engine.Parked()
		expect(t, "parked writes", len(parked), 0)
		b.expectValidStream(runID)
	})
}

func TestAPersonSayingItDidNotHappenFailsTheStepWithoutItsFallback(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		runID := parkARun(b)
		if _, err := b.engine.Settle(runID, engine.Settlement{By: personName}); err != nil {
			t.Fatalf("settle: %v", err)
		}
		b.engine.Wait()
		expect(t, "status", b.status(runID), store.RunFailed)
		expect(t, "step", b.stepResult(runID, refundPath).Status, events.StatusFailed)
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 1)
		expect(t, "fallback sends", len(b.stub.CallsTo(workertest.EndpointExecute, manualPath)), 0)
		expect(t, "next step", len(b.stub.CallsTo(workertest.EndpointExecute, "after")), 0)
		b.expectValidStream(runID)
	})
}

func TestASecondSettlementIsRefused(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		runID := parkARun(b)
		if _, err := b.engine.Settle(runID, engine.Settlement{Happened: true, By: personName}); err != nil {
			t.Fatalf("settle: %v", err)
		}
		b.engine.Wait()
		_, err := b.engine.Settle(runID, engine.Settlement{Happened: true, By: "bo"})
		if !errors.Is(err, engine.ErrNotParked) {
			t.Errorf("got %v, want ErrNotParked", err)
		}
		expect(t, "reconciled events", len(named(b.events(runID), events.NameWriteReconciled)), 1)
	})
}

func TestSettlingAnUnknownRunIsNotFound(t *testing.T) {
	inBubble(t, func(b *bench) {
		_, err := b.engine.Settle("nobody", engine.Settlement{})
		if !errors.Is(err, store.ErrNotFound) {
			b.t.Errorf("got %v, want ErrNotFound", err)
		}
	})
}

func TestSettlingARunWithNoUnknownWriteIsRefused(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		runID := b.runToRest(planOf(t, codeA), nil)
		run, _, err := b.store.LoadRun(runID)
		if err != nil {
			t.Fatalf("load: %v", err)
		}
		run.Status = store.RunParked
		if err := b.store.UpdateRun(run); err != nil {
			t.Fatalf("update: %v", err)
		}
		if _, err := b.engine.Settle(runID, engine.Settlement{}); !errors.Is(err, engine.ErrNotParked) {
			t.Errorf("got %v, want ErrNotParked", err)
		}
	})
}
