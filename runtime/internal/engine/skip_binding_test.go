package engine_test

import (
	"context"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const skippedAsk = failingAsk + `}`

func skipTheApproval(b *bench) {
	b.stub.On(askPath, workertest.Script{Condition: conditionFalse()})
}

// The mapping gives 40 at the skip and 99999 at the send. The fix proves the send matches what the skip recorded; it
// does not prove the false was true.
func TestAnInputChangedBetweenASkipAndTheSendIsRefused(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		skipTheApproval(b)
		b.stub.On(refundPath, mapRefundOf(40.0, 99999.0))
		runID := b.runToRest(planOf(t, skippedAsk, loneWrite), refundOf(40.0))
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
		refused := named(b.events(runID), events.NameApprovalRefused)
		if len(refused) != 1 {
			t.Fatalf("got %d approval.refused, want 1", len(refused))
		}
		reason, _ := refused[0].Value["reason"].(string)
		if !strings.Contains(reason, askPath) || !strings.Contains(reason, amountKey) {
			t.Errorf("got %q, want the approval and the field named", reason)
		}
		expect(t, "run status", b.status(runID), store.RunFailed)
	})
}

func TestASkipRecordsItsDigestAndTheSameInputIsSentOnce(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		skipTheApproval(b)
		b.stub.On(refundPath, mapRefundOf(40.0))
		runID := b.runToRest(planOf(t, skippedAsk, loneWrite), refundOf(40.0))
		expect(t, "run status", b.status(runID), store.RunCompleted)
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 1)
		res := b.stepResult(runID, askPath)
		expect(t, "approval status", res.Status, events.StatusSkipped)
		if res.Binding == nil || !res.Binding.Skipped || res.Binding.Digest == "" {
			t.Fatalf("got %+v, want a digest with skipped true", res.Binding)
		}
		expect(t, "no operation id at the skip", res.Binding.OperationID, "")
		operation := b.stub.CallsTo(workertest.EndpointExecute, refundPath)[0].OperationID
		if operation == "" {
			t.Errorf("the send has no operation id")
		}
		sent := named(b.events(runID), events.NameWriteSent)
		expect(t, "digest at the send", sent[0].Value["digest"], any(res.Binding.Digest))
	})
}

func mapFails(failure error) func(wire.MapRequest) (wire.MapResponse, error) {
	return func(wire.MapRequest) (wire.MapResponse, error) { return wire.MapResponse{}, failure }
}

type unbindableWrite struct {
	name  string
	write workertest.Script
	want  string
}

func unbindableWrites() []unbindableWrite {
	return []unbindableWrite{
		{
			"a mapping needing a key a later step makes",
			workertest.Script{Map: mapFails(&wire.CallError{Message: "compute is not in the context"})},
			"compute",
		},
		{
			"a mapping that gives no object",
			workertest.Script{Map: func(wire.MapRequest) (wire.MapResponse, error) {
				return wire.MapResponse{Input: "text"}, nil
			}},
			"not an object",
		},
		{"a worker with no answer on the mapping", workertest.Script{Map: mapFails(wire.ErrNoAnswer)}, askPath},
	}
}

func TestASkipThatCannotBindFailsTheApprovalAndNothingIsSent(t *testing.T) {
	for _, tc := range unbindableWrites() {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				t := b.t
				skipTheApproval(b)
				b.stub.On(refundPath, tc.write)
				runID := b.runToRest(planOf(t, skippedAsk, loneWrite), nil)
				expect(t, "run status", b.status(runID), store.RunFailed)
				expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
				res := b.stepResult(runID, askPath)
				expect(t, "approval status", res.Status, events.StatusFailed)
				for _, part := range []string{askPath, tc.want} {
					if !strings.Contains(res.Error, part) {
						t.Errorf("got %q, want it to name %s", res.Error, part)
					}
				}
				found := b.events(runID)
				expect(t, "skips", len(named(found, events.NameApprovalSkipped)), 0)
				expect(t, "requests", len(named(found, events.NameApprovalRequested)), 0)
			})
		})
	}
}

func TestShowFailingOnAFalseConditionFailsTheApprovalAndNothingIsSent(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On(askPath, workertest.Script{
			Condition: conditionFalse(),
			Map:       mapFails(&wire.CallError{Message: "show broke"}),
		})
		b.stub.On(refundPath, mapRefundOf(40.0))
		runID := b.runToRest(planOf(t, skippedAsk, loneWrite), nil)
		expect(t, "approval status", b.stepResult(runID, askPath).Status, events.StatusFailed)
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
	})
}

func TestASkipWithoutOneWriteInReachFailsTheApproval(t *testing.T) {
	cases := []struct {
		name  string
		steps []string
	}{
		{"no write by that id", []string{strings.Replace(skippedAsk, `"binds":"refund"`, `"binds":"nothing"`, 1)}},
		{"two candidate writes", []string{
			skippedAsk,
			`{"id":"a","kind":"sequence","steps":[` + loneWrite + `]}`,
			`{"id":"b","kind":"sequence","steps":[` + loneWrite + `]}`,
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				t := b.t
				skipTheApproval(b)
				runID := b.runToRest(planOf(t, tc.steps...), nil)
				expect(t, "run status", b.status(runID), store.RunFailed)
				expect(t, "approval status", b.stepResult(runID, askPath).Status, events.StatusFailed)
				expect(t, "sends", len(typedCalls(b, workertest.EndpointExecute)), 0)
			})
		})
	}
}

func typedCalls(b *bench, endpoint string) []workertest.Call {
	found := []workertest.Call{}
	for _, call := range b.stub.Calls() {
		if call.Endpoint == endpoint {
			found = append(found, call)
		}
	}
	return found
}

func TestASkipThatCannotBindStopsTheRunWhereTheApprovalSaysStop(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		skipTheApproval(b)
		b.stub.On(refundPath, workertest.Script{Map: mapFails(&wire.CallError{Message: brokenMessage})})
		runID := b.runToRest(planOf(t, failingAsk+`,"otherwise":{"action":"stop"}}`, loneWrite), nil)
		expect(t, "run status", b.status(runID), store.RunStopped)
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
	})
}

// An optional approval carries the plan on after its skip fails; the write it binds still may not go.
func TestAWriteBehindAnOptionalApprovalThatCouldNotBindIsRefused(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		skipTheApproval(b)
		calls := 0
		b.stub.On(refundPath, workertest.Script{Map: func(wire.MapRequest) (wire.MapResponse, error) {
			calls++
			if calls == 1 {
				return wire.MapResponse{}, &wire.CallError{Message: brokenMessage}
			}
			return wire.MapResponse{Input: map[string]any{amountKey: 40.0}}, nil
		}})
		runID := b.runToRest(planOf(t, failingAsk+`,"optional":true}`, loneWrite), nil)
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
		expect(t, "refusals", len(named(b.events(runID), events.NameApprovalRefused)), 1)
	})
}

const lowering = `{"id":"second","kind":"approval","approvers":["lead"],"via":{"email":true},"canChange":["amount"],` +
	`"binds":"refund"}`

func TestALaterApproverLoweringAnAmountAfterASkipStopsWithNoSend(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		skipTheApproval(b)
		b.stub.On(refundPath, workertest.Script{Map: func(req wire.MapRequest) (wire.MapResponse, error) {
			amount := 140.0
			if shown, ok := req.Context["second"].(map[string]any); ok && shown[amountKey] != nil {
				amount, _ = shown[amountKey].(float64)
			}
			return wire.MapResponse{Input: map[string]any{amountKey: amount}}, nil
		}})
		b.stub.On("second", workertest.Script{
			Map: func(wire.MapRequest) (wire.MapResponse, error) {
				return wire.MapResponse{Input: map[string]any{amountKey: 140.0}}, nil
			},
		})
		runID := b.runToRest(planOf(t, skippedAsk, lowering, loneWrite), map[string]any{amountKey: 140.0})
		b.answer(pendingApproval(b).ID, approveWith(map[string]any{amountKey: 120.0}))
		expect(t, "run status", b.status(runID), store.RunFailed)
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
		refused := named(b.events(runID), events.NameApprovalRefused)
		if len(refused) != 1 || !strings.Contains(asText(t, refused[0].Value), `the approval at large`) {
			t.Errorf("got %+v, want the skipped approval named", refused)
		}
	})
}

// A sibling saving after the false was given must not reach the digest: the two calls read one context.
func TestTheFalseAndTheDigestReadOneContext(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		asked := make(chan struct{})
		b.stub.On("g.large", workertest.Script{
			Condition: func(wire.ConditionRequest) (wire.ConditionResponse, error) {
				close(asked)
				synctest.Wait()
				return wire.ConditionResponse{Result: false}, nil
			},
		})
		b.stub.On("g.first", workertest.Script{
			Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
				<-asked
				return wire.ExecuteResponse{Output: "saved after the false"}, nil
			},
		})
		b.stub.On(refundPath, mapRefundOf(40.0))
		group := `{"id":"g","kind":"parallel","steps":[` + codeA + `,` + skippedAsk + `]}`
		b.runToRest(planOf(t, group, loneWrite), nil)
		calls := b.stub.CallsTo(workertest.EndpointMap, refundPath)
		if len(calls) == 0 {
			t.Fatalf("the bound write was never mapped")
		}
		var req wire.MapRequest
		decodeRaw(t, calls[0].Raw, &req)
		if _, saw := req.Context["first"]; saw {
			t.Errorf("the digest read a value the false never saw: %v", req.Context)
		}
	})
}

func TestAFalseOnAGroupSkipsAnApprovalAndAWriteBothInsideIt(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On("g", workertest.Script{Condition: conditionFalse()})
		group := `{"id":"g","kind":"sequence","condition":{"reads":["a"]},"steps":[` + plainBind + `,` + loneWrite + `]}`
		runID := b.runToRest(planOf(t, group), nil)
		expect(t, "run status", b.status(runID), store.RunCompleted)
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, groupRefundPath)), 0)
	})
}
