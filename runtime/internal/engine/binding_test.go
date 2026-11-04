package engine_test

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	failingAsk = `{"id":"large","kind":"approval","approvers":["lead"],"via":{"email":true},"binds":"refund",` +
		`"condition":{"reads":["order.total"]}`
	plainBind = `{"id":"large","kind":"approval","approvers":["lead"],"via":{"email":true},"binds":"refund"}`
	loneWrite = `{"id":"refund","kind":"tool","tool":"issue-refund","access":"write"}`
)

func brokenCondition() workertest.Script {
	return workertest.Script{Condition: conditionBroken()}
}

// @obligation AC-26
func TestAFailedApprovalRefusesItsWriteEvenWhenThePlanCarriesOn(t *testing.T) {
	cases := []struct {
		name string
		rest string
	}{
		{"optional", `,"optional":true}`},
		{"otherwise continue", `,"otherwise":{"action":"continue"}}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				t := b.t
				b.stub.On(askPath, brokenCondition())
				executeScript(b, "1042", noAnswer)
				runID := b.runToRest(planOf(t, failingAsk+tc.rest, loneWrite), nil)
				expect(t, "approval", b.stepResult(runID, askPath).Status, events.StatusFailed)
				res := b.stepResult(runID, refundPath)
				expect(t, "write outcome", res.Status, store.StepRefused)
				expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
				expect(t, "approval.refused events", len(named(b.events(runID), events.NameApprovalRefused)), 1)
				expect(t, "run status", b.status(runID), store.RunFailed)
				b.expectValidStream(runID)
			})
		})
	}
}

func TestAnApprovalInAGroupStillGuardsAWriteAfterTheGroup(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On("g.large", brokenCondition())
		group := `{"id":"g","kind":"sequence","optional":true,"steps":[` + failingAsk + `,"optional":true}]}`
		runID := b.runToRest(planOf(t, group, loneWrite), nil)
		expect(t, "write outcome", b.stepResult(runID, refundPath).Status, store.StepRefused)
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
	})
}

func TestAnApprovalInAGroupBindsAWriteAfterTheGroup(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On(refundPath, workertest.Script{
			Map: func(wire.MapRequest) (wire.MapResponse, error) {
				return wire.MapResponse{Input: map[string]any{orderKey: "1042"}}, nil
			},
		})
		group := `{"id":"g","kind":"sequence","steps":[` + plainBind + `]}`
		runID := b.runToRest(planOf(t, group, loneWrite), nil)
		binds := pendingApproval(b).Binds
		expect(t, "bound path", binds, refundPath)
		b.answer(pendingApproval(b).ID, approveWith(nil))
		expect(t, "status", b.status(runID), store.RunCompleted)
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 1)
	})
}

func TestAnApprovalInASkippedGroupCountsAsSkipped(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On("g", workertest.Script{Condition: conditionFalse()})
		group := `{"id":"g","kind":"sequence","condition":{"reads":["a"]},"steps":[` + plainBind + `]}`
		runID := b.runToRest(planOf(t, group, loneWrite), nil)
		expect(t, "status", b.status(runID), store.RunCompleted)
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 1)
	})
}

func TestABindingLooksInTheApprovalsOwnGroupFirst(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		other := `{"id":"gx","kind":"sequence","steps":[` + loneWrite + `]}`
		group := `{"id":"g","kind":"sequence","steps":[` + plainBind + `,` + loneWrite + `]}`
		b.stub.On("g.refund", workertest.Script{
			Map: func(wire.MapRequest) (wire.MapResponse, error) {
				return wire.MapResponse{Input: map[string]any{orderKey: "1042"}}, nil
			},
		})
		b.runToRest(planOf(t, other, group), nil)
		expect(t, "bound path", pendingApproval(b).Binds, "g.refund")
		if !strings.HasPrefix(pendingApproval(b).Path, "g.") {
			t.Errorf("got %s, want the approval in the group", pendingApproval(b).Path)
		}
	})
}

const fourEyesAsk = `{"id":"large","kind":"approval","approvers":["lead","finance"],"count":2,"via":{"email":true},` +
	`"canChange":["amount"],"binds":"refund"}`

// @obligation AC-28
func TestALaterChangeNeedsTheEarlierApproverAgainBeforeTheWriteRuns(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On(askPath, workertest.Script{
			Map: func(wire.MapRequest) (wire.MapResponse, error) {
				return wire.MapResponse{Input: map[string]any{orderKey: "1042", amountKey: 140.0}}, nil
			},
		})
		b.stub.On(refundPath, workertest.Script{
			Map: func(req wire.MapRequest) (wire.MapResponse, error) {
				return wire.MapResponse{Input: refundInput(req)}, nil
			},
		})
		runID := b.runToRest(planOf(t, fourEyesAsk, loneWrite), nil)
		id := pendingApproval(b).ID
		b.answer(id, store.Answer{By: personName, Decision: store.ApprovalApproved})
		b.answer(id, store.Answer{
			By: "bo", Decision: store.ApprovalApproved, Change: map[string]any{amountKey: 90.0},
		})
		expect(t, "status after the change", b.status(runID), store.RunWaiting)
		expect(t, "sends after the change", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
		answered := named(b.events(runID), events.NameApprovalAnswered)
		expect(t, "received after the change", answered[1].Value["received"], any(1))
		messages, _ := b.store.Outbox()
		expect(t, "messages: the ask and the ask again", len(messages), 2)
		b.answer(id, store.Answer{By: personName, Decision: store.ApprovalApproved})
		expect(t, "status after approving again", b.status(runID), store.RunCompleted)
		calls := b.stub.CallsTo(workertest.EndpointExecute, refundPath)
		if len(calls) != 1 || !strings.Contains(string(calls[0].Raw), `"amount":90`) {
			t.Errorf("got %+v, want amount 90 sent once", calls)
		}
		b.expectValidStream(runID)
	})
}
