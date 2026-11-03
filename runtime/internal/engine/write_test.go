package engine_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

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
	b.stub.On("order", outputs(map[string]any{"id": id, "total": 140.0}))
	b.stub.On(refundPath, workertest.Script{
		Map: func(wire.MapRequest) (wire.MapResponse, error) {
			return wire.MapResponse{Input: map[string]any{"orderId": id, amountKey: 140.0}}, nil
		},
	})
}

type executeFunc = func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error)

func executeScript(b *bench, id string, execute executeFunc) {
	b.stub.On(refundPath, workertest.Script{
		Map: func(wire.MapRequest) (wire.MapResponse, error) {
			return wire.MapResponse{Input: map[string]any{"orderId": id, amountKey: 140.0}}, nil
		},
		Execute: execute,
	})
}

func eventIndex(found []events.Event, match func(events.Event) bool) int {
	return slices.IndexFunc(found, match)
}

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
	expect(t, "sentence", res.Error, "already done once for order 1042")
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

func TestTheFallbackRunsAfterAFailedOutcome(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		forOrder(b, "1042")
		executeScript(b, "1042", func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			return wire.ExecuteResponse{}, &wire.CallError{Message: "declined by the bank", Retryable: true}
		})
		b.stub.On(manualPath, outputs(map[string]any{"ok": true, "reference": "manual"}))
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
		if !ok || output["reference"] != "manual" {
			t.Errorf("the context under refund: got %v, want the fallback's output", req.Context[refundPath])
		}
		b.expectValidStream(runID)
	})
}

func TestAWriteWithNoAnswerIsUnknownAndASameIdRetryResolvesIt(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		executeScript(b, "1042", func(_ context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			if req.Attempt == 1 {
				return wire.ExecuteResponse{}, wire.ErrNoAnswer
			}
			return wire.ExecuteResponse{Output: map[string]any{"ok": true}}, nil
		})
		runID := b.runToRest(planOf(t, idempotent), nil)
		calls := b.stub.CallsTo(workertest.EndpointExecute, refundPath)
		if len(calls) != 2 || calls[0].OperationID != calls[1].OperationID {
			t.Fatalf("got %+v, want a retry under the same id", calls)
		}
		if got := len(b.stub.CallsTo(workertest.EndpointExecute, manualPath)); got != 0 {
			t.Errorf("the fallback ran %d times after an unknown outcome", got)
		}
		reconciled := named(b.events(runID), events.NameWriteReconciled)
		if len(reconciled) != 1 || reconciled[0].Value["resolvedBy"] != "retry" || reconciled[0].Value["outcome"] != "done" {
			t.Errorf("got %+v, want write.reconciled by retry, done", reconciled)
		}
		if got := b.status(runID); got != store.RunCompleted {
			t.Errorf("status: got %s, want completed", got)
		}
		b.expectValidStream(runID)
	})
}

func noAnswer(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
	return wire.ExecuteResponse{}, wire.ErrNoAnswer
}

func TestAnUnknownWriteParksTheRunWhenNoRetryCanResolveIt(t *testing.T) {
	cases := []struct {
		name  string
		step  string
		tries int
	}{
		{"no idempotency declared", refundNoIdempotency, 1},
		{"retries used up", idempotent, 2},
		{"idempotency without retention", refundNoRetention, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				executeScript(b, "1042", noAnswer)
				runID := b.runToRest(planOf(b.t, tc.step, afterStep), nil)
				expect(b.t, "tries", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), tc.tries)
				expectParked(b, runID)
			})
		})
	}
}

func expectParked(b *bench, runID string) {
	t := b.t
	t.Helper()
	expect(t, "status", b.status(runID), store.RunParked)
	found := b.events(runID)
	expect(t, "step status", finishedStatus(t, found, refundPath), events.StatusParked)
	expect(t, "run.parked events", len(named(found, events.NameRunParked)), 1)
	expect(t, "calls after the write", len(b.stub.CallsTo(workertest.EndpointExecute, "after")), 0)
	unresolved, err := b.store.Unresolved(runID)
	if err != nil || len(unresolved) != 1 || unresolved[0].Status != store.OpUnknown {
		t.Errorf("got %+v, %v, want one unknown operation", unresolved, err)
	}
	b.expectValidStream(runID)
}

const (
	refundNoIdempotency = `{"id":"refund","kind":"tool","tool":"issue-refund","access":"write"}`
	refundNoRetention   = `{"id":"refund","kind":"tool","tool":"issue-refund","access":"write",` +
		`"idempotency":{"supported":true}}`
)

func TestAnUnknownWritePastItsRetentionIsNotRetried(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		step := `{"id":"refund","kind":"tool","tool":"issue-refund","access":"write",` +
			`"retry":{"backoff":[60]},"idempotency":{"supported":true,"retention":"1m"}}`
		executeScript(b, "1042", func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			<-time.After(2 * time.Minute)
			return wire.ExecuteResponse{}, wire.ErrNoAnswer
		})
		runID := b.runToRest(planOf(t, step), nil)
		if got := len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)); got != 1 {
			t.Errorf("got %d tries, want no retry past retention", got)
		}
		if got := b.status(runID); got != store.RunParked {
			t.Errorf("status: got %s, want parked", got)
		}
	})
}

func TestARetryThatAnswersWithAFailureEndsTheUnknownAsFailed(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		executeScript(b, "1042", func(_ context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			if req.Attempt == 1 {
				return wire.ExecuteResponse{}, wire.ErrNoAnswer
			}
			return wire.ExecuteResponse{}, &wire.CallError{Message: "refused by the bank"}
		})
		b.stub.On(manualPath, outputs(map[string]any{"ok": true}))
		runID := b.runToRest(planOf(t, idempotent), nil)
		reconciled := named(b.events(runID), events.NameWriteReconciled)
		if len(reconciled) != 1 || reconciled[0].Value["outcome"] != "failed" {
			t.Errorf("got %+v, want write.reconciled failed", reconciled)
		}
		if got := len(b.stub.CallsTo(workertest.EndpointExecute, manualPath)); got != 1 {
			t.Errorf("the fallback ran %d times, want once after a definite failure", got)
		}
	})
}

func TestARemapThatFailsWhileUnknownParksTheRun(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		maps := 0
		b.stub.On(refundPath, workertest.Script{
			Map: func(wire.MapRequest) (wire.MapResponse, error) {
				maps++
				if maps > 1 {
					return wire.MapResponse{}, &wire.CallError{Message: "the worker is confused"}
				}
				return wire.MapResponse{Input: map[string]any{amountKey: 1.0}}, nil
			},
			Execute: noAnswer,
		})
		runID := b.runToRest(planOf(t, idempotent), nil)
		if got := b.status(runID); got != store.RunParked {
			t.Errorf("status: got %s, want parked", got)
		}
	})
}

func TestARemapThatFailsAfterAFailedTryFailsTheStep(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		maps := 0
		b.stub.On("order", outputs(map[string]any{"id": "1042"}))
		b.stub.On(refundPath, workertest.Script{
			Map: func(wire.MapRequest) (wire.MapResponse, error) {
				maps++
				if maps > 1 {
					return wire.MapResponse{}, &wire.CallError{Message: "the worker is confused"}
				}
				return wire.MapResponse{Input: map[string]any{amountKey: 1.0}}, nil
			},
			Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
				return wire.ExecuteResponse{}, &wire.CallError{Message: busyMessage, Retryable: true}
			},
		})
		runID := b.runToRest(planOf(t, orderOutput, refundWrite), nil)
		if got := b.stepResult(runID, refundPath).Status; got != events.StatusFailed {
			t.Errorf("got %s, want failed", got)
		}
	})
}
