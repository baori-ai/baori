package engine_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine"
	settling "github.com/baori-ai/baori/runtime/internal/engine/answering"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const shapedWrite = `{"id":"refund","kind":"tool","tool":"issue-refund","access":"write","unique":["order.id"],` +
	`"output":{"type":"object","required":["amount"],"properties":{"amount":{"type":"number"}}}}`

func parkShaped(b *bench) string {
	b.t.Helper()
	b.stub.On("order", outputs(map[string]any{"id": "1042"}))
	executeScript(b, "1042", noAnswer)
	runID := b.runToRest(planOf(b.t, parkingStep, shapedWrite, afterStep), nil)
	expect(b.t, "status", b.status(runID), store.RunParked)
	return runID
}

func TestAC29ASettlementWithoutTheNeededFieldOrWithAWrongTypeIsRefusedAndStaysParked(t *testing.T) {
	inBubble(t, func(b *bench) {
		runID := parkShaped(b)
		parked, _ := b.engine.Parked()
		expect(t, "needs", strings.Join(parked[0].Needs, ","), "amount")
		for _, output := range []map[string]any{nil, {"amount": "lots"}} {
			_, err := b.engine.Settle(runID, engine.Settlement{
				OperationID: parkedOperation(b), Happened: true, By: personName, Output: output,
			})
			if !errors.Is(err, settling.ErrSettleOutput) || !strings.Contains(err.Error(), amountKey) ||
				strings.Contains(err.Error(), "lots") {
				t.Errorf("the settlement must be refused naming amount, got %v", err)
			}
			expect(t, "status", b.status(runID), store.RunParked)
		}
	})
}

func TestAC30AC32AC33ASettledOutputIsReadLaterAndAuditedWithoutItsValuesAndNeverSent(t *testing.T) {
	inBubble(t, func(b *bench) {
		runID := parkShaped(b)
		operation := parkedOperation(b)
		sends := len(b.stub.CallsTo(workertest.EndpointExecute, refundPath))
		_, err := b.engine.Settle(runID, engine.Settlement{
			OperationID: operation, Happened: true, By: personName, Output: map[string]any{amountKey: 140.5},
		})
		if err != nil {
			t.Fatalf("a valid settlement must be taken, got %v", err)
		}
		b.engine.Wait()
		expect(t, "status", b.status(runID), store.RunCompleted)
		expect(t, "settled value", asText(t, b.stepResult(runID, refundPath).Output), `{"amount":140.5}`)
		later := b.stub.CallsTo(workertest.EndpointMap, "after")
		if len(later) != 1 || !strings.Contains(string(later[0].Raw), `"refund":{"amount":140.5}`) {
			t.Errorf("a later mapping must read refund.amount, got %+v", later)
		}
		reconciled := named(b.events(runID), events.NameWriteReconciled)
		if len(reconciled) != 1 || reconciled[0].By != personName ||
			strings.Contains(asText(t, reconciled[0].Value), "140.5") {
			t.Errorf("the audit event must name who settled without the values, got %+v", reconciled)
		}
		again := engine.Settlement{OperationID: operation, Happened: true, By: personName}
		if _, err := b.engine.Settle(runID, again); err == nil {
			t.Error("a second settlement must be refused")
		}
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), sends)
	})
}
