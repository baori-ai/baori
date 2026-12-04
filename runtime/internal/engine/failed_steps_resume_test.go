package engine_test

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

// @obligation AC-49
func TestAFailedStepIsStillKnownAfterAResumeOnANewEngine(t *testing.T) {
	cases := []struct{ name, step, failing string }{
		{"an optional step", compiledScreen, screenPath},
		{"an optional child", lookups(compiledScreen, otherLookup), lookupsScreen},
		{
			"a required child of an optional group",
			`{"id":"lookups","kind":"parallel","optional":true,"steps":[` + requiredScreen + `]}`, lookupsScreen,
		},
		{"a step inside an optional sub-agent", inSub(carriesOn, requiredScreen), subScreen},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b, _ := overHTTP(t)
			scriptFragment(b, "nothing-reads-this")
			screenFails(b, tc.failing)
			second := approvalReading(againPath, "", readsScreen)
			runID := b.runToRest(planOf(t, tc.step, largeReading(readsScreen), second, compiledPay), fragmentInput())
			expectAsked(b, runID)

			b.engine.Close()
			fresh := engineOn(b, b.stub)
			t.Cleanup(fresh.Close)
			b.engine = fresh
			b.answer(pendingApproval(b).ID, approveWith(nil))

			expect(t, "status at the second approval", b.status(runID), store.RunWaiting)
			again := pendingApproval(b)
			expect(t, "second approval", again.Path, againPath)
			expect(t, "sends before the second answer", paySends(b), 0)
			expect(t, "approval.skipped events", len(named(b.events(runID), events.NameApprovalSkipped)), 0)
			b.answer(again.ID, approveWith(nil))
			expect(t, "sends", paySends(b), 1)
			expect(t, "final status", b.status(runID), store.RunCompleted)
			b.expectValidStream(runID)
		})
	}
}

// @obligation AC-49
func TestReadsThatMayBeIncompleteDecideNothing(t *testing.T) {
	partial := strings.Replace(largeReading(orderTotalRead), `"title"`, `"readsPartial":true,"title"`, 1)
	b, _ := overHTTP(t)
	scriptFragment(b, "healthy")
	runID := b.runToRest(planOf(t, compiledScreen, partial, compiledPay), refundOf(140.0))
	expect(t, "approval", b.stepResult(runID, askPath).Status, events.StatusSkipped)
	expect(t, "sends", paySends(b), 1)
}

// @obligation AC-49 AC-50
func TestTheRefundPlanAsksAtFortyWhenTheCustomerFailed(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		scriptRefund(b, 40)
		b.stub.On("lookups.customer", workertest.Script{
			Map:     mapTo(map[string]any{customerKey: customerID}),
			Execute: alwaysFails().Execute,
		})
		runID := b.runToRest(refundPlan(t), refundTicket())
		expect(t, "approval.skipped events", len(named(b.events(runID), events.NameApprovalSkipped)), 0)
		expect(t, "sends before an answer", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
		expect(t, "status", b.status(runID), store.RunWaiting)
		expectFailedShown(b, runID, "lookups.customer")
		expect(t, "listed", pendingApproval(b).FailedSteps[0].Path, "lookups.customer")
		b.answer(pendingApproval(b).ID, approveWith(nil))
		expect(t, "status at the second approval", b.status(runID), store.RunWaiting)
		expect(t, "sends before the second answer", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
		answerFourEyes(b)
		expect(t, "approval.requested events", len(named(b.events(runID), events.NameApprovalRequested)), 2)
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 1)
		expect(t, "final status", b.status(runID), store.RunCompleted)
		b.expectValidStream(runID)
	})
}

// @obligation AC-49 AC-50
func TestTheRefundPlanSkipsBothApprovalsAtFortyWhenTheLookupIsHealthy(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		scriptRefund(b, 40)
		runID := b.runToRest(refundPlan(t), refundTicket())
		expect(t, "approval.requested events", len(named(b.events(runID), events.NameApprovalRequested)), 0)
		expect(t, "approval.skipped events", len(named(b.events(runID), events.NameApprovalSkipped)), 2)
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 1)
		expect(t, "final status", b.status(runID), store.RunCompleted)
	})
}

// answerFourEyes gives the refund plan's second approval its two answers.
func answerFourEyes(b *bench) {
	b.t.Helper()
	second := pendingApproval(b)
	expect(b.t, "second approval", second.Path, "fourEyes")
	for _, name := range []string{"lead", "finance"} {
		b.answer(second.ID, store.Answer{By: name, Decision: store.ApprovalApproved})
	}
}

func fragmentInput() map[string]any {
	return map[string]any{orderKey: "1042"}
}

// expectToldOfTheFailure checks the message to the approvers names the failed step as well.
func expectToldOfTheFailure(b *bench) {
	b.t.Helper()
	messages, err := b.store.Outbox()
	if err != nil {
		b.t.Fatalf("reading the outbox: %v", err)
	}
	if len(messages) != 1 || !strings.Contains(messages[0].Text, screenPath) {
		b.t.Errorf("got %+v in the outbox, want one message naming the failed step", messages)
	}
}

// toolFailed is the run error code of a step that failed with no failure handling left.
const toolFailed = "tool_failed"

// TestAC1104AFailedToolAGateNotReadAndARefusedWriteEachEndTheRunWithACatalogCode refuses the write by mapping it
// without the order id schemaWrite needs, so nothing is sent.
//
// @obligation AC-1104
func TestAC1104AFailedToolAGateNotReadAndARefusedWriteEachEndTheRunWithACatalogCode(t *testing.T) {
	cases := []struct {
		name  string
		steps []string
		setUp func(b *bench)
	}{
		{"a tool with no fallback", []string{requiredScreen}, func(b *bench) { b.stub.On(screenPath, alwaysFails()) }},
		{"a gate that could not be read", []string{plainGate}, func(b *bench) {
			b.stub.On(gatePath, workertest.Script{Condition: conditionFails(&wire.CallError{Message: screenThrew})})
		}},
		{"a write the guard refused", []string{schemaWrite}, func(b *bench) {
			b.stub.On(refundPath, workertest.Script{Map: func(wire.MapRequest) (wire.MapResponse, error) {
				return wire.MapResponse{Input: map[string]any{}}, nil
			}})
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				tc.setUp(b)
				runID := b.runToRest(planOf(b.t, tc.steps...), nil)
				last := lastEvent(b.t, b.events(runID))
				expect(b.t, "the last event", last.Type, events.TypeRunError)
				expect(b.t, "its code", last.Code, toolFailed)
				expect(b.t, "described", store.Describe(last.Code) != store.NoDescription, true)
				expect(b.t, "status", b.status(runID), store.RunFailed)
				b.expectValidStream(runID)
			})
		})
	}
}

// @obligation AC-1104
func TestAC1104AStepWhoseTicketExpiredKeepsItsOwnCode(t *testing.T) {
	expect(t, "expired", store.Describe("ticket_expired") != store.NoDescription, true)
	expect(t, "tool failed", store.Describe(toolFailed) != store.NoDescription, true)
}
