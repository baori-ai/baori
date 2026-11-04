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
