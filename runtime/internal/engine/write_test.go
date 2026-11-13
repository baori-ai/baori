package engine_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	orderOutput = `{"id":"order","kind":"code"}`
	refundWrite = `{"id":"refund","kind":"tool","tool":"issue-refund","access":"write","retry":{"tries":2},` +
		`"unique":["order.id"],"orUse":{"id":"manualRefund","kind":"tool","tool":"manual-refund","access":"write"}}`
	idempotent = `{"id":"refund","kind":"tool","tool":"issue-refund","access":"write",` +
		`"idempotency":{"supported":true,"retention":"24h","scope":"account"},` +
		`"orUse":{"id":"manualRefund","kind":"tool","tool":"manual-refund","access":"write"}}`
	refundPath = "refund"
	manualPath = "refund.manualRefund"
)

// forOrder scripts the order step and the refund's mapping, for one order id.
func forOrder(b *bench, id string) {
	b.stub.On("order", outputs(map[string]any{"id": id, totalKey: 140.0}))
	b.stub.On(refundPath, workertest.Script{
		Map: func(wire.MapRequest) (wire.MapResponse, error) {
			return wire.MapResponse{Input: map[string]any{orderKey: id, amountKey: 140.0}}, nil
		},
	})
}

type executeFunc = func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error)

func executeScript(b *bench, id string, execute executeFunc) {
	b.stub.On(refundPath, workertest.Script{
		Map: func(wire.MapRequest) (wire.MapResponse, error) {
			return wire.MapResponse{Input: map[string]any{orderKey: id, amountKey: 140.0}}, nil
		},
		Execute: execute,
	})
}

func eventIndex(found []events.Event, match func(events.Event) bool) int {
	return slices.IndexFunc(found, match)
}

// @obligation AC-9
func TestAWriteIsOnRecordBeforeItLeaves(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		forOrder(b, "1042")
		var seen []store.Operation
		executeScript(b, "1042", func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			runs, _ := b.store.Runs("")
			seen, _ = b.store.Unresolved(runs[0].ID)
			return wire.ExecuteResponse{Output: map[string]any{"ok": true}}, nil
		})
		runID := b.runToRest(planOf(t, orderOutput, refundWrite), nil)
		calls := b.stub.CallsTo(workertest.EndpointExecute, refundPath)
		if len(calls) != 1 || !strings.HasPrefix(calls[0].OperationID, "op_") {
			t.Fatalf("got %+v, want one call with an operation id", calls)
		}
		if len(seen) != 1 || seen[0].ID != calls[0].OperationID || seen[0].Status != store.OpSent {
			t.Errorf("during /execute the store held %+v, want the operation the stub got, as sent", seen)
		}
		expectSentBeforeResult(t, b.events(runID))
		unresolved, _ := b.store.Unresolved(runID)
		expect(t, "unresolved operations", len(unresolved), 0)
		b.expectValidStream(runID)
	})
}

func expectSentBeforeResult(t *testing.T, found []events.Event) {
	t.Helper()
	sent := eventIndex(found, func(e events.Event) bool { return e.Name == events.NameWriteSent })
	result := eventIndex(found, func(e events.Event) bool {
		return e.Type == events.TypeToolCallResult && strings.HasPrefix(e.ToolCallID, refundPath)
	})
	if sent < 0 || result < 0 || sent > result {
		t.Errorf("write.sent at %d and the result at %d, want write.sent first", sent, result)
	}
}

// @obligation AC-9
func TestEveryTryOfAWriteReusesItsOperationIdAndAnotherRunGetsANewOne(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		tries := 0
		execute := func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			tries++
			if tries == 1 {
				return wire.ExecuteResponse{}, &wire.CallError{Message: busyMessage, Retryable: true}
			}
			return wire.ExecuteResponse{Output: map[string]any{"ok": true}}, nil
		}
		forOrder(b, "1042")
		executeScript(b, "1042", execute)
		b.runToRest(planOf(t, orderOutput, refundWrite), nil)
		calls := b.stub.CallsTo(workertest.EndpointExecute, refundPath)
		if len(calls) != 2 || calls[0].OperationID != calls[1].OperationID || calls[1].Attempt != 2 {
			t.Fatalf("got %+v, want two tries under one id", calls)
		}
		forOrder(b, "1043")
		executeScript(b, "1043", execute)
		b.runToRest(planOf(t, orderOutput, refundWrite), nil)
		again := b.stub.CallsTo(workertest.EndpointExecute, refundPath)
		if got := again[len(again)-1].OperationID; got == calls[0].OperationID {
			t.Errorf("another run reused the operation id %s", got)
		}
	})
}

// @obligation AC-9
func TestAChangedInputUnderTheSameOperationIsRefused(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		amount := 140.0
		b.stub.On("order", outputs(map[string]any{"id": "1042"}))
		b.stub.On(refundPath, workertest.Script{
			Map: func(wire.MapRequest) (wire.MapResponse, error) {
				amount += 10
				return wire.MapResponse{Input: map[string]any{amountKey: amount}}, nil
			},
			Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
				return wire.ExecuteResponse{}, &wire.CallError{Message: busyMessage, Retryable: true}
			},
		})
		runID := b.runToRest(planOf(t, orderOutput, refundWrite), nil)
		got := b.stepResult(runID, refundPath)
		if got.Status != store.StepRefused || !strings.Contains(got.Error, "changed under the same operation") {
			t.Errorf("got %+v, want the second try refused", got)
		}
		if calls := b.stub.CallsTo(workertest.EndpointExecute, refundPath); len(calls) != 1 {
			t.Errorf("got %d calls, want the changed try never sent", len(calls))
		}
		b.expectValidStream(runID)
	})
}

// @obligation AC-10
func TestASecondClaimOfTheSameKeyIsRefusedEveryTime(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		forOrder(b, "1042")
		first := b.runToRest(planOf(t, orderOutput, refundWrite), nil)
		expect(t, "first run", b.status(first), store.RunCompleted)
		for range 2 {
			expectRefusedClaim(b)
		}
		expect(t, "refund sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 1)
		expect(t, "fallback sends", len(b.stub.CallsTo(workertest.EndpointExecute, manualPath)), 0)
	})
}

func expectRefusedClaim(b *bench) {
	t := b.t
	t.Helper()
	runID := b.runToRest(planOf(t, orderOutput, refundWrite), nil)
	res := b.stepResult(runID, refundPath)
	expect(t, "step outcome", res.Status, store.StepRefused)
	expect(t, "sentence", res.Error, "already done once for order 1042: "+
		"the unique rule on issue-refund allows one for each order, and the store keeps it across a restart, "+
		"so removing storage/baori.db resets it on fakes")
	expect(t, "guard.blocked events", len(named(b.events(runID), events.NameGuardBlocked)), 1)
	expect(t, "run status", b.status(runID), store.RunFailed)
	b.expectValidStream(runID)
}

func TestAWriteMissingItsUniqueValueIsRefused(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		runID := b.runToRest(planOf(t, refundWrite), nil)
		res := b.stepResult(runID, refundPath)
		if res.Status != store.StepRefused || !strings.Contains(res.Error, "needs order.id") {
			t.Errorf("got %+v, want it refused naming order.id", res)
		}
	})
}

// @obligation AC-8
func TestTheFallbackRunsAfterAFailedOutcome(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		forOrder(b, "1042")
		executeScript(b, "1042", func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			return wire.ExecuteResponse{}, &wire.CallError{Message: "declined by the bank", Retryable: true}
		})
		b.stub.On(manualPath, outputs(map[string]any{"ok": true, referenceKey: manualQueue}))
		runID := b.runToRest(planOf(t, orderOutput, refundWrite, afterStep), nil)
		if got := len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)); got != 2 {
			t.Errorf("the refund ran %d times, want both tries", got)
		}
		found := b.events(runID)
		if got := named(found, events.NameFallbackUsed); len(got) != 1 {
			t.Errorf("got %d fallback.used, want 1", len(got))
		}
		if got := len(b.stub.CallsTo(workertest.EndpointExecute, manualPath)); got != 1 {
			t.Errorf("the fallback ran %d times, want once", got)
		}
		var req wire.ExecuteRequest
		decodeRaw(t, b.stub.CallsTo(workertest.EndpointExecute, "after")[0].Raw, &req)
		output, ok := req.Context[refundPath].(map[string]any)
		if !ok || output[referenceKey] != manualQueue {
			t.Errorf("the context under refund: got %v, want the fallback's output", req.Context[refundPath])
		}
		b.expectValidStream(runID)
	})
}

// operationLog records each status an operation is given, in order.
type operationLog struct {
	store.Store
	statuses []string
}

func (l *operationLog) CreateOperation(op store.Operation) error {
	l.statuses = append(l.statuses, op.Status)
	return l.Store.CreateOperation(op)
}

func (l *operationLog) UpdateOperation(id string, outcome store.Outcome) error {
	l.statuses = append(l.statuses, outcome.Status)
	return l.Store.UpdateOperation(id, outcome)
}

// @obligation AC-9
func TestAWriteGoesFromPendingThroughSentToDone(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		log := &operationLog{Store: b.store}
		e := b.engineOver(log)
		defer e.Close()
		atExecute := []string{}
		executeScript(b, "1042", func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			atExecute = slices.Clone(log.statuses)
			return wire.ExecuteResponse{Output: map[string]any{"ok": true}}, nil
		})
		if _, err := e.Start(engine.StartRequest{Plan: planOf(t, refundNoIdempotency)}); err != nil {
			t.Fatalf("start: %v", err)
		}
		e.Wait()
		if want := []string{store.OpPending, store.OpSent}; !slices.Equal(atExecute, want) {
			t.Errorf("at /execute: got %v, want %v", atExecute, want)
		}
		if want := []string{store.OpPending, store.OpSent, store.OpDone}; !slices.Equal(log.statuses, want) {
			t.Errorf("after: got %v, want %v", log.statuses, want)
		}
	})
}
