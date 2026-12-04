package engine_test

import (
	"context"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	plainAsk = `{"id":"ask","kind":"approval","approvers":["lead"],"via":{"email":true}}`
	askTwo   = `{"id":"two","kind":"approval","approvers":["lead"],"via":{"slack":"#s"}}`
)

func TestAnApprovalInsideAGroupResumesWithoutStartingTheGroupAgain(t *testing.T) {
	cases := []struct {
		name  string
		group string
		path  string
	}{
		{"sequence", `{"id":"g","kind":"sequence","steps":[` + codeA + `,` + plainAsk + `,` + codeB + `]}`, "g"},
		{"parallel", `{"id":"g","kind":"parallel","steps":[` + codeA + `,` + plainAsk + `,` + codeB + `]}`, "g"},
		{
			"sub-agent",
			`{"id":"g","kind":"agent","agent":"sub","plan":{"plan":1,"agent":"sub","version":"1.0.0",` +
				`"steps":[` + codeA + `,` + plainAsk + `,` + codeB + `]}}`, "g",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				runID := b.runToRest(planOf(b.t, tc.group, afterStep), nil)
				expect(b.t, "status", b.status(runID), store.RunWaiting)
				b.answer(pendingApproval(b).ID, approveWith(nil))
				expect(b.t, "final status", b.status(runID), store.RunCompleted)
				found := b.events(runID)
				starts := 0
				for _, path := range startedPaths(found) {
					if path == tc.path {
						starts++
					}
				}
				expect(b.t, "group starts", starts, 1)
				expect(b.t, "first child runs", len(b.stub.CallsTo(workertest.EndpointExecute, "g.first")), 1)
				expect(b.t, "next step runs", len(b.stub.CallsTo(workertest.EndpointExecute, "after")), 1)
				b.expectValidStream(runID)
			})
		})
	}
}

func TestChildrenOfAFinishedGroupComeBackIntoTheContextOnResume(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On("g.first", outputs("kept"))
		group := `{"id":"g","kind":"parallel","steps":[` + codeA + `]}`
		b.runToRest(planOf(t, group, plainAsk, afterStep), nil)
		b.answer(pendingApproval(b).ID, approveWith(nil))
		call := b.stub.CallsTo(workertest.EndpointExecute, "after")[0]
		if !strings.Contains(string(call.Raw), `"first":"kept"`) {
			t.Errorf("got %s, want the child's output in the context", call.Raw)
		}
	})
}

func TestTwoApprovalsInAParallelGroupBothHaveToBeAnswered(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		group := `{"id":"g","kind":"parallel","steps":[` + plainAsk + `,` + askTwo + `]}`
		runID := b.runToRest(planOf(t, group, afterStep), nil)
		pending, err := b.store.PendingApprovals()
		if err != nil || len(pending) != 2 {
			t.Fatalf("got %v, %v, want two approvals", pending, err)
		}
		b.answer(pending[0].ID, approveWith(nil))
		expect(t, "status after one", b.status(runID), store.RunWaiting)
		b.answer(pending[1].ID, approveWith(nil))
		expect(t, "status after both", b.status(runID), store.RunCompleted)
		expect(t, "next step runs", len(b.stub.CallsTo(workertest.EndpointExecute, "after")), 1)
		b.expectValidStream(runID)
	})
}

func TestAnUnknownWriteParksTheRunEvenWhenASiblingFailed(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		sent := make(chan struct{})
		b.stub.On("g.refund", workertest.Script{
			Map: func(wire.MapRequest) (wire.MapResponse, error) {
				return wire.MapResponse{Input: map[string]any{amountKey: 1.0}}, nil
			},
			Execute: func(ctx context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
				close(sent)
				return noAnswer(ctx, req)
			},
		})
		b.stub.On("g.first", workertest.Script{
			Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
				<-sent
				return wire.ExecuteResponse{}, &wire.CallError{Message: brokenMessage}
			},
		})
		group := `{"id":"g","kind":"parallel","steps":[` + refundNoIdempotency + `,` + codeA + `]}`
		runID := b.runToRest(planOf(t, group), nil)
		expect(t, "status", b.status(runID), store.RunParked)
		if _, err := b.engine.Parked(); err != nil {
			t.Fatalf("parked: %v", err)
		}
	})
}

func TestASiblingWaitingForAPersonIsDroppedWhenTheGroupFails(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On("g.first", alwaysFails())
		group := `{"id":"g","kind":"parallel","steps":[` + plainAsk + `,` + codeA + `]}`
		runID := b.runToRest(planOf(t, group), nil)
		expect(t, "status", b.status(runID), store.RunFailed)
	})
}

func TestARunThatFinishedStaysFinishedWhenAnotherApprovalIsAnswered(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On("g.first", alwaysFails())
		group := `{"id":"g","kind":"parallel","steps":[` + plainAsk + `,` + codeA + `]}`
		runID := b.runToRest(planOf(t, group), nil)
		before := len(typed(b.events(runID), events.TypeRunFinished))
		b.answer(pendingApproval(b).ID, approveWith(nil))
		expect(t, "RUN_FINISHED events", len(typed(b.events(runID), events.TypeRunFinished)), before)
		expect(t, "status", b.status(runID), store.RunFailed)
	})
}

func TestASubAgentWhoseOutputCannotBeAskedFailsTheStep(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On("fraud", workertest.Script{
			Output: func(wire.OutputRequest) (wire.OutputResponse, error) {
				return wire.OutputResponse{}, &wire.CallError{Message: "no output"}
			},
		})
		runID := b.runToRest(planOf(t, fraudAgent), nil)
		expect(t, "step status", b.stepResult(runID, "fraud").Status, events.StatusFailed)
	})
}

func TestARunWhoseOutputCannotBeAskedFails(t *testing.T) {
	cases := []struct {
		name    string
		failure error
		want    string
	}{
		{"the worker says no", &wire.CallError{Message: "no output"}, "output_failed"},
		{"the worker is gone", wire.ErrUnreachable, "worker_unreachable"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				b.stub.On("", workertest.Script{
					Output: func(wire.OutputRequest) (wire.OutputResponse, error) { return wire.OutputResponse{}, tc.failure },
				})
				p := decodePlan(b.t, `{"plan":1,"agent":"demo","version":"1.0.0","output":{"type":"object"},"steps":[`+codeA+`]}`)
				runID := b.runToRest(p, nil)
				last := lastEvent(b.t, b.events(runID))
				expect(b.t, "last event", last.Type, events.TypeRunError)
				expect(b.t, "code", last.Code, tc.want)
				expect(b.t, "status", b.status(runID), store.RunFailed)
			})
		})
	}
}

func TestAWriteWithAKeyFromTheInputNamesItInTheSentence(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		step := `{"id":"x","kind":"tool","tool":"t","access":"write","unique":["input.orderId"]}`
		input := map[string]any{orderKey: "7"}
		b.runToRest(planOf(t, step), input)
		second := b.runToRest(planOf(t, step), input)
		expect(t, "sentence", b.stepResult(second, stepX).Error, "already done once for orderId 7: "+
			"the unique rule on t allows one for each orderId, and the store keeps it across a restart, "+
			"so removing storage/baori.db resets it on fakes")
	})
}

func TestInLiveModeTheUniqueSentenceTeachesNoRestart(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.engine = b.newEngine(engine.ModeLive)
		step := `{"id":"x","kind":"tool","tool":"t","access":"write","unique":["input.orderId"]}`
		input := map[string]any{orderKey: "7"}
		b.runToRest(planOf(t, step), input)
		second := b.runToRest(planOf(t, step), input)
		expect(t, "sentence", b.stepResult(second, stepX).Error, "already done once for orderId 7")
	})
}

func TestAUniquePathThroughAValueThatIsNotAnObjectIsRefused(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		step := `{"id":"x","kind":"tool","tool":"t","access":"write","unique":["input.orderId.deep"]}`
		runID := b.runToRest(planOf(t, step), map[string]any{orderKey: "7"})
		expect(t, "outcome", b.stepResult(runID, stepX).Status, store.StepRefused)
	})
}
