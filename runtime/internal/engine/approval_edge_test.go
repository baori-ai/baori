package engine_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

func TestAChangeRerunsTheConditionAndTheBoundEventSaysHowItCameOut(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		scriptApproval(b)
		first := true
		script := workertest.Script{
			Map: func(wire.MapRequest) (wire.MapResponse, error) {
				return wire.MapResponse{Input: map[string]any{orderKey: "1042", amountKey: 140.0}}, nil
			},
			Condition: func(req wire.ConditionRequest) (wire.ConditionResponse, error) {
				if first {
					first = false
					return wire.ConditionResponse{Result: true}, nil
				}
				shown, _ := req.Context[askPath].(map[string]any)
				return wire.ConditionResponse{Result: shown[amountKey] != 80.0}, nil
			},
		}
		b.stub.On(askPath, script)
		runID := b.runToRest(planOf(t, askStep, boundWrite), nil)
		b.answer(pendingApproval(b).ID, approveWith(map[string]any{amountKey: 80.0}))
		expect(t, "condition calls", len(b.stub.CallsTo(workertest.EndpointCondition, askPath)), 2)
		bound := named(b.events(runID), events.NameApprovalBound)
		if len(bound) != 1 || bound[0].Value["conditionHolds"] != false {
			t.Errorf("got %+v, want the rerun's result on approval.bound", bound)
		}
		expect(t, "the approval still stands", b.status(runID), store.RunCompleted)
	})
}

func TestAConditionThatFailsOnRerunFailsTheStepAndTheWriteNeverRuns(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		scriptApproval(b)
		first := true
		b.stub.On(askPath, workertest.Script{
			Condition: func(wire.ConditionRequest) (wire.ConditionResponse, error) {
				if first {
					first = false
					return wire.ConditionResponse{Result: true}, nil
				}
				return wire.ConditionResponse{}, &wire.CallError{Message: brokenMessage}
			},
		})
		runID := b.runToRest(planOf(t, askStep, boundWrite), nil)
		b.answer(pendingApproval(b).ID, approveWith(map[string]any{amountKey: 80.0}))
		expect(t, "step status", b.stepResult(runID, askPath).Status, events.StatusFailed)
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
	})
}

func TestTwoApproversAreBothNeeded(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		step := `{"id":"large","kind":"approval","approvers":["lead","finance"],"count":2,"via":{"email":true}}`
		runID := b.runToRest(planOf(t, step, afterStep), nil)
		id := pendingApproval(b).ID
		b.answer(id, store.Answer{By: personName, Decision: store.ApprovalApproved})
		expect(t, "status after one answer", b.status(runID), store.RunWaiting)
		expect(t, "calls after one answer", len(b.stub.CallsTo(workertest.EndpointExecute, "after")), 0)
		b.answer(id, store.Answer{By: "bo", Decision: store.ApprovalApproved})
		expect(t, "status after two answers", b.status(runID), store.RunCompleted)
		output, _ := b.stepResult(runID, askPath).Output.(map[string]any)
		by, _ := output["by"].([]any)
		expect(t, "names on the output", len(by), 2)
		answered := named(b.events(runID), events.NameApprovalAnswered)
		expect(t, "received on the last answer", answered[1].Value["received"], any(2))
		b.expectValidStream(runID)
	})
}

func TestTheApproverNameIsRecordedAsUnverified(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		step := `{"id":"large","kind":"approval","approvers":["lead","finance"],"count":2,"via":{"email":true}}`
		b.runToRest(planOf(t, step), nil)
		b.answer(pendingApproval(b).ID, store.Answer{By: "anyone at all", Decision: store.ApprovalApproved})
		answers := pendingApproval(b).Answers
		if len(answers) != 1 || answers[0].By != "anyone at all" || !answers[0].Unverified {
			t.Errorf("got %+v, want the name as given, unverified", answers)
		}
	})
}

func TestAnApprovalThatBindsNothingFound(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		step := `{"id":"large","kind":"approval","approvers":["lead"],"via":{"email":true},"binds":"missing"}`
		runID := b.runToRest(planOf(t, step), nil)
		res := b.stepResult(runID, askPath)
		expect(t, "status", res.Status, events.StatusFailed)
		if !strings.Contains(res.Error, "binds missing") {
			t.Errorf("got %q, want it to name the missing step", res.Error)
		}
	})
}

func TestABoundWriteThatMapsToSomethingElseFailsTheApproval(t *testing.T) {
	cases := []struct {
		name string
		mapR func(wire.MapRequest) (wire.MapResponse, error)
	}{
		{"not an object", func(wire.MapRequest) (wire.MapResponse, error) {
			return wire.MapResponse{Input: "text"}, nil
		}},
		{"the worker fails", func(wire.MapRequest) (wire.MapResponse, error) {
			return wire.MapResponse{}, &wire.CallError{Message: "no"}
		}},
		{"not encodable", func(wire.MapRequest) (wire.MapResponse, error) {
			return wire.MapResponse{Input: map[string]any{"x": make(chan int)}}, nil
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				b.stub.On(refundPath, workertest.Script{Map: tc.mapR})
				runID := b.runToRest(planOf(b.t, askStep, boundWrite), nil)
				expect(b.t, "status", b.stepResult(runID, askPath).Status, events.StatusFailed)
			})
		})
	}
}

func TestAConditionThatFailsBeforeAskingFailsTheApproval(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On(askPath, workertest.Script{
			Condition: func(wire.ConditionRequest) (wire.ConditionResponse, error) {
				return wire.ConditionResponse{}, &wire.CallError{Message: brokenMessage}
			},
		})
		runID := b.runToRest(planOf(t, askStep, boundWrite), nil)
		expect(t, "status", b.stepResult(runID, askPath).Status, events.StatusFailed)
	})
}

func TestAnApprovalStillWaitingAuthorisesNoWrite(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On("both.flow.delay", workertest.Script{
			Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
				synctest.Wait()
				return wire.ExecuteResponse{}, nil
			},
		})
		b.stub.On("both.flow.refund", workertest.Script{
			Map: func(req wire.MapRequest) (wire.MapResponse, error) {
				return wire.MapResponse{Input: refundInput(req)}, nil
			},
		})
		unconditioned := `"condition":{"reads":["order.total"],"label":"when over 100",` +
			`"check":{"read":"input","op":"===","value":"never"}},`
		ask := strings.Replace(askStep, unconditioned, "", 1)
		sequence := `{"id":"flow","kind":"sequence","steps":[{"id":"delay","kind":"code"},` + boundWrite + `]}`
		group := `{"id":"both","kind":"parallel","steps":[` + ask + `,` + sequence + `]}`
		runID := b.runToRest(planOf(t, group), nil)
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, "both.flow.refund")), 0)
		res := b.stepResult(runID, "both.flow.refund")
		expect(t, "outcome", res.Status, store.StepRefused)
		if !strings.Contains(res.Error, "has not finished with an answer") {
			t.Errorf("got %q, want it to say the approval is unanswered", res.Error)
		}
	})
}

func TestAnAnswerForARunThatIsGoneIsReported(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		cases := []store.Approval{
			{ID: "no-run", RunID: "nobody", Path: askPath, Approvers: []string{"a"}, Count: 1, Status: store.ApprovalPending},
		}
		for _, approval := range cases {
			if err := b.store.CreateApproval(approval); err != nil {
				t.Fatalf("create: %v", err)
			}
			if _, err := b.engine.Answer(approval.ID, approveWith(nil)); err == nil {
				t.Errorf("got no error, want the run reported missing")
			}
		}
	})
}

func TestAnAnswerForAStepThatIsGoneIsReported(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		runID := b.runToRest(planOf(t, codeA), nil)
		approval := store.Approval{
			ID: "no-step", RunID: runID, Path: "nothing", Approvers: []string{"a"}, Count: 1, Status: store.ApprovalPending,
		}
		if err := b.store.CreateApproval(approval); err != nil {
			t.Fatalf("create: %v", err)
		}
		if _, err := b.engine.Answer(approval.ID, approveWith(nil)); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("got %v, want ErrNotFound", err)
		}
	})
}

// @obligation AC-7
func TestTwoAnswersAtOnceResumeTheRunOnce(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		scriptApproval(b)
		runID := b.runToRest(planOf(t, askStep, boundWrite), nil)
		id := pendingApproval(b).ID
		var owner sync.WaitGroup
		errs := make([]error, 2)
		for i, name := range []string{personName, "bo"} {
			owner.Go(func() {
				_, errs[i] = b.engine.Answer(id, store.Answer{By: name, Decision: store.ApprovalApproved, Revision: 1})
			})
		}
		owner.Wait()
		b.engine.Wait()
		refused := 0
		for _, err := range errs {
			if errors.Is(err, store.ErrAlreadyAnswered) {
				refused++
			}
		}
		expect(t, "refused answers", refused, 1)
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 1)
		expect(t, "finishes", len(typed(b.events(runID), events.TypeRunFinished)), 1)
		b.expectValidStream(runID)
	})
}
