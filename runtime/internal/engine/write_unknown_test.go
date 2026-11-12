package engine_test

import (
	"context"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

// @obligation AC-8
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
		if len(reconciled) != 1 || reconciled[0].Value["outcome"] != outcomeFailed {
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

func TestAWriteThatOutlivesItsTimeoutIsUnknown(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		step := `{"id":"refund","kind":"tool","tool":"issue-refund","access":"write","timeout":"5s"}`
		begin := time.Now()
		executeScript(b, "1042", func(ctx context.Context, _ wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			<-ctx.Done()
			return wire.ExecuteResponse{}, wire.ErrNoAnswer
		})
		runID := b.runToRest(planOf(t, step), nil)
		expect(t, "time taken", time.Since(begin), 5*time.Second)
		expect(t, "status", b.status(runID), store.RunParked)
	})
}
