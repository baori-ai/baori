package engine_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

// The steps below are what packages/baori compiles from
// this.step(Screen).with(scr).optional().approval(Large).when((c) => c.screen?.risky).step(Pay).with(pay), with the
// retry, idempotency and title fields kept, so the guard is proven on the plan an author really gets.
const (
	screenPath      = "screen"
	payPath         = "pay"
	againPath       = "again"
	fallbackPath    = "screen.backup"
	subScreen       = "sub.screen"
	groupKey        = "lookups"
	readsSub        = "sub.risky"
	lookupsScreen   = "lookups.screen"
	plainEnd        = `,"title":"Sub"}`
	readsScreen     = "screen.risky"
	screenThrew     = "the screen mapping threw"
	failedStepsKey  = "baori.failedSteps"
	compiledTool    = `"kind":"tool","tool":"screen","access":"read","reads":["input.orderId"],`
	compiledRetry   = `"retry":{"tries":3,"backoff":[1,5],"timeout":"10s"}`
	compiledScreen  = `{"id":"screen","title":"Screen","optional":true,` + compiledTool + compiledRetry + `}`
	requiredScreen  = `{"id":"screen","title":"Screen",` + compiledTool + compiledRetry + `}`
	continuedScreen = `{"id":"screen","otherwise":{"action":"continue"},` + compiledTool + compiledRetry + `}`
	compiledPay     = `{"id":"pay","kind":"tool","title":"Pay","tool":"pay","access":"write",` +
		`"reads":["input.orderId","large.amount"],"unique":["input.orderId"],` +
		`"idempotency":{"supported":true,"retention":"24h","scope":"account"},"reconcile":true,"approval":"large"}`
	otherLookup = `{"id":"other","kind":"code"}`
	backupStep  = `{"id":"backup","kind":"code"}`
)

// largeReading is the compiled approval with the condition reading the given context paths.
func largeReading(reads ...string) string {
	return approvalReading("large", `"binds":"pay",`, reads...)
}

func approvalReading(id, extra string, reads ...string) string {
	return `{"id":"` + id + `","kind":"approval","title":"Large","approval":"large",` + extra +
		`"condition":{"reads":["` + strings.Join(reads, `","`) + `"],"label":"when screen risky",` +
		`"check":{"read":"input","op":"===","value":"never"}},` +
		`"approvers":["lead"],"count":1,"via":{"email":true},"shows":["input.orderId"],"canChange":["amount"]}`
}

// readsRisky answers a condition the way the worker runs c => c.screen?.risky: a missing screen reads as false.
func readsRisky(key string) func(wire.ConditionRequest) (wire.ConditionResponse, error) {
	return func(req wire.ConditionRequest) (wire.ConditionResponse, error) {
		screen, _ := req.Context[key].(map[string]any)
		risky, _ := screen["risky"].(bool)
		return wire.ConditionResponse{Result: risky}, nil
	}
}

func scriptFragment(b *bench, conditionKey string) {
	b.t.Helper()
	b.stub.On(askPath, workertest.Script{
		Map: func(wire.MapRequest) (wire.MapResponse, error) {
			return wire.MapResponse{Input: refundOf(140.0)}, nil
		},
		Condition: readsRisky(conditionKey),
	})
	b.stub.On(againPath, workertest.Script{
		Map: func(wire.MapRequest) (wire.MapResponse, error) {
			return wire.MapResponse{Input: refundOf(140.0)}, nil
		},
		Condition: readsRisky(conditionKey),
	})
	b.stub.On(payPath, workertest.Script{
		Map: func(req wire.MapRequest) (wire.MapResponse, error) {
			shown, _ := req.Context[askPath].(map[string]any)
			amount, known := shown[amountKey]
			if !known {
				amount = 140.0
			}
			return wire.MapResponse{Input: refundOf(amount)}, nil
		},
	})
}

func screenFails(b *bench, paths ...string) {
	b.t.Helper()
	for _, path := range paths {
		b.stub.On(path, workertest.Script{
			Map: func(wire.MapRequest) (wire.MapResponse, error) {
				return wire.MapResponse{}, &wire.CallError{Message: screenThrew}
			},
		})
	}
}

func paySends(b *bench) int {
	b.t.Helper()
	return len(b.stub.CallsTo(workertest.EndpointExecute, payPath))
}

// shownOnTheRequest gives the shows of the only approval.requested event of a run.
func shownOnTheRequest(b *bench, runID string) map[string]any {
	b.t.Helper()
	requested := named(b.events(runID), events.NameApprovalRequested)
	if len(requested) != 1 {
		b.t.Fatalf("got %d approval.requested events, want 1", len(requested))
	}
	shows, ok := requested[0].Value["shows"].(map[string]any)
	if !ok {
		b.t.Fatalf("got shows of %T, want an object", requested[0].Value["shows"])
	}
	return shows
}

func expectFailedShown(b *bench, runID, path string) {
	b.t.Helper()
	text := asText(b.t, shownOnTheRequest(b, runID)[failedStepsKey])
	if !strings.Contains(text, `"`+path+`"`) {
		b.t.Errorf("got %s on the request, want the failed step %s", text, path)
	}
}

func expectAsked(b *bench, runID string) {
	b.t.Helper()
	expect(b.t, "status", b.status(runID), store.RunWaiting)
	expect(b.t, "approval.skipped events", len(named(b.events(runID), events.NameApprovalSkipped)), 0)
	expect(b.t, "sends before an answer", paySends(b), 0)
	b.expectValidStream(runID)
}

// @obligation AC-49
func TestAFalseAfterAFailedOptionalStepAsksAPersonBeforeAnythingIsSent(t *testing.T) {
	for _, read := range []string{readsScreen, screenPath, orderTotalRead, "screens.risky"} {
		t.Run(read, func(t *testing.T) {
			b, _ := overHTTP(t)
			scriptFragment(b, screenPath)
			screenFails(b, screenPath)
			runID := b.runToRest(planOf(t, compiledScreen, largeReading(read), compiledPay), fragmentInput())
			expectAsked(b, runID)
			expect(t, "the failed step", b.stepResult(runID, screenPath).Status, events.StatusFailed)
			expectFailedShown(b, runID, screenPath)
			expectToldOfTheFailure(b)
			if text := asText(t, shownOnTheRequest(b, runID)[failedStepsKey]); !strings.Contains(text, screenThrew) {
				t.Errorf("got %s on the request, want why it failed", text)
			}
			expect(t, "shown amount", asText(t, shownOnTheRequest(b, runID)[amountKey]), "140")
			pending := pendingApproval(b)
			if _, inRecord := pending.Shows[failedStepsKey]; inRecord {
				t.Error("the failed step is in what the person approves")
			}
			b.answer(pending.ID, approveWith(nil))
			expect(t, "sends", paySends(b), 1)
			expect(t, "final status", b.status(runID), store.RunCompleted)
			if _, inOutput := b.stepResult(runID, askPath).Output.(map[string]any)[failedStepsKey]; inOutput {
				t.Error("the failed step is in the approval's output")
			}
			b.expectValidStream(runID)
		})
	}
}

// @obligation AC-49
func TestAHealthyFalseStillSkipsTheApprovalAndSends(t *testing.T) {
	for _, read := range []string{readsScreen, screenPath, orderTotalRead} {
		t.Run(read, func(t *testing.T) {
			b, _ := overHTTP(t)
			scriptFragment(b, screenPath)
			b.stub.On(screenPath, outputs(map[string]any{"risky": false}))
			runID := b.runToRest(planOf(t, compiledScreen, largeReading(read), compiledPay), refundOf(140.0))
			expect(t, "approval", b.stepResult(runID, askPath).Status, events.StatusSkipped)
			expect(t, "approval.requested events", len(named(b.events(runID), events.NameApprovalRequested)), 0)
			expect(t, "sends", paySends(b), 1)
			expect(t, "final status", b.status(runID), store.RunCompleted)
			b.expectValidStream(runID)
		})
	}
}

// @obligation AC-49
func TestATrueBesideAFailedStepIsAskedAsAnyOther(t *testing.T) {
	b, _ := overHTTP(t)
	scriptFragment(b, screenPath)
	screenFails(b, screenPath)
	b.stub.On(askPath, workertest.Script{
		Map: func(wire.MapRequest) (wire.MapResponse, error) {
			return wire.MapResponse{Input: refundOf(140.0)}, nil
		},
	})
	runID := b.runToRest(planOf(t, compiledScreen, largeReading(readsScreen), compiledPay), fragmentInput())
	expectAsked(b, runID)
	if _, shown := shownOnTheRequest(b, runID)[failedStepsKey]; shown {
		t.Error("a true is a plain request, and this one names a failed step")
	}
}

// @obligation AC-49
func TestADeclineOfAnApprovalAskedOverAFailedStepSendsNothing(t *testing.T) {
	b, _ := overHTTP(t)
	scriptFragment(b, screenPath)
	screenFails(b, screenPath)
	runID := b.runToRest(planOf(t, compiledScreen, largeReading(readsScreen), compiledPay), fragmentInput())
	b.answer(pendingApproval(b).ID, store.Answer{By: approverName, Decision: store.ApprovalDeclined})
	expect(t, "sends", paySends(b), 0)
	expect(t, "final status", b.status(runID), store.RunStopped)
}

// @obligation AC-49
func TestAChangeOnAnApprovalAskedOverAFailedStepSendsTheApprovedValue(t *testing.T) {
	b, _ := overHTTP(t)
	scriptFragment(b, screenPath)
	screenFails(b, screenPath)
	runID := b.runToRest(planOf(t, compiledScreen, largeReading(readsScreen), compiledPay), fragmentInput())
	b.answer(pendingApproval(b).ID, approveWith(map[string]any{amountKey: 90.0}))
	sends := b.stub.CallsTo(workertest.EndpointExecute, payPath)
	if len(sends) != 1 {
		t.Fatalf("got %d sends, want 1", len(sends))
	}
	expect(t, "sent", asText(t, sends[0].Input), asText(t, refundOf(90.0)))
	expect(t, "final status", b.status(runID), store.RunCompleted)
}

// @obligation AC-49
func TestAStepWhoseFallbackAnsweredHasNotFailed(t *testing.T) {
	cases := []struct{ name, step string }{
		{"a plain step", `{"id":"screen","orUse":` + backupStep + `,` + compiledTool + compiledRetry + `}`},
		{
			"a group whose own condition threw, so its children never ran",
			`{"id":"lookups","kind":"sequence","condition":{"reads":["input.orderId"],"label":"when wanted"},` +
				`"orUse":` + backupStep + `,"steps":[` + otherLookup + `]}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b, _ := overHTTP(t)
			scriptFragment(b, "healthy")
			screenFails(b, screenPath)
			b.stub.On(groupKey, workertest.Script{
				Condition: func(wire.ConditionRequest) (wire.ConditionResponse, error) {
					return wire.ConditionResponse{}, &wire.CallError{Message: screenThrew}
				},
			})
			runID := b.runToRest(planOf(t, tc.step, largeReading(readsScreen), compiledPay), refundOf(140.0))
			expect(t, "approval", b.stepResult(runID, askPath).Status, events.StatusSkipped)
			expect(t, "approval.skipped events", len(named(b.events(runID), events.NameApprovalSkipped)), 1)
			expect(t, "sends", paySends(b), 1)
			expect(t, "final status", b.status(runID), store.RunCompleted)
		})
	}
}

// @obligation AC-49
func TestAFallbackThatGaveNoAnswerLeavesTheStepFailed(t *testing.T) {
	skipped := `{"id":"screen","orUse":{"id":"backup","kind":"code",` +
		`"condition":{"reads":["input.orderId"],"label":"when wanted"}},` + compiledTool + compiledRetry + `}`
	b, _ := overHTTP(t)
	scriptFragment(b, "healthy")
	screenFails(b, screenPath)
	b.stub.On(fallbackPath, workertest.Script{Condition: readsRisky("nothing")})
	runID := b.runToRest(planOf(t, skipped, largeReading(readsScreen), compiledPay), fragmentInput())
	expect(t, "the fallback", b.stepResult(runID, fallbackPath).Status, events.StatusSkipped)
	expectAsked(b, runID)
	expectFailedShown(b, runID, screenPath)
}

// @obligation AC-49
func TestAChildThatFailedInsideAGroupCountsEvenWhenTheGroupsFallbackAnswered(t *testing.T) {
	group := `{"id":"lookups","kind":"sequence","orUse":` + backupStep + `,"steps":[` + requiredScreen + `]}`
	b, _ := overHTTP(t)
	scriptFragment(b, "healthy")
	screenFails(b, lookupsScreen)
	runID := b.runToRest(planOf(t, group, largeReading(readsScreen), compiledPay), fragmentInput())
	expect(t, "the group's fallback", b.stepResult(runID, "lookups.backup").Status, events.StatusDone)
	expectAsked(b, runID)
	expectFailedShown(b, runID, lookupsScreen)
}

// @obligation AC-49
func TestASiblingCutOffInAParallelGroupCountsOnceItIsRecordedFailed(t *testing.T) {
	cutOff := `{"id":"lookups","kind":"parallel","optional":true,"steps":[` + requiredScreen + `,` + otherLookup + `]}`
	b, _ := overHTTP(t)
	scriptFragment(b, "healthy")
	started := make(chan struct{})
	b.stub.On("lookups.other", workertest.Script{
		Execute: func(ctx context.Context, _ wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			close(started)
			<-ctx.Done()
			return wire.ExecuteResponse{}, wire.ErrNoAnswer
		},
	})
	b.stub.On(lookupsScreen, workertest.Script{
		Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			<-started
			return wire.ExecuteResponse{}, &wire.CallError{Message: screenThrew}
		},
	})
	runID := b.runToRest(planOf(t, cutOff, largeReading(readsScreen), compiledPay), fragmentInput())
	expect(t, "the cut-off sibling", b.stepResult(runID, "lookups.other").Status, events.StatusFailed)
	expectAsked(b, runID)
	expectFailedShown(b, runID, "lookups.other")
	expectFailedShown(b, runID, lookupsScreen)
}

func inSub(ending string, steps ...string) string {
	return subAgent(ending, strings.Join(steps, ","))
}

func failedInsideCases() []struct {
	name, step, failing, shown string
} {
	optionalGroup := func(kind string, steps ...string) string {
		return fmt.Sprintf(`{"id":"lookups","kind":%q,"optional":true,"steps":[%s]}`, kind, strings.Join(steps, ","))
	}
	return []struct {
		name, step, failing, shown string
	}{
		{"continue", continuedScreen, screenPath, screenPath},
		{
			"a fallback that failed too",
			`{"id":"screen","orUse":{"id":"backup","kind":"code","optional":true},` + compiledTool + compiledRetry + `}`,
			screenPath + "," + fallbackPath, fallbackPath,
		},
		{"an optional child", lookups(compiledScreen, otherLookup), lookupsScreen, lookupsScreen},
		{
			"a required child of an optional parallel",
			optionalGroup("parallel", requiredScreen, otherLookup), lookupsScreen, lookupsScreen,
		},
		{"the optional parallel itself", optionalGroup("parallel", requiredScreen, otherLookup), lookupsScreen, groupKey},
		{
			"a child that never ran",
			optionalGroup("sequence", otherLookup, requiredScreen, `{"id":"never","kind":"code"}`),
			lookupsScreen, "lookups.never",
		},
		{"an optional sub-agent itself", inSub(carriesOn, requiredScreen), subScreen, "sub"},
		{"a step inside an optional sub-agent", inSub(carriesOn, requiredScreen), subScreen, subScreen},
		{"a carried failure inside a sub-agent", inSub(plainEnd, compiledScreen), subScreen, subScreen},
		{"a nested group", inSub(carriesOn, lookups(compiledScreen)), "sub.lookups.screen", "sub.lookups.screen"},
	}
}

// @obligation AC-49
func TestAFailedStepInsideAGroupOrSubAgentIsFound(t *testing.T) {
	for _, tc := range failedInsideCases() {
		t.Run(tc.name, func(t *testing.T) {
			b, _ := overHTTP(t)
			scriptFragment(b, "nothing-reads-this")
			screenFails(b, strings.Split(tc.failing, ",")...)
			runID := b.runToRest(planOf(t, tc.step, largeReading(orderTotalRead), compiledPay), fragmentInput())
			expectAsked(b, runID)
			expectFailedShown(b, runID, tc.shown)
			b.answer(pendingApproval(b).ID, approveWith(nil))
			expect(t, "sends", paySends(b), 1)
			expect(t, "final status", b.status(runID), store.RunCompleted)
		})
	}
}

// @obligation AC-49
func TestAnApprovalInsideASubAgentSeesAFailureInItsOwnContext(t *testing.T) {
	b, _ := overHTTP(t)
	b.stub.On("sub."+askPath, workertest.Script{
		Map: func(wire.MapRequest) (wire.MapResponse, error) {
			return wire.MapResponse{Input: refundOf(140.0)}, nil
		},
		Condition: readsRisky(screenPath),
	})
	screenFails(b, subScreen)
	sub := inSub(plainEnd, compiledScreen, approvalReading(askPath, "", readsScreen))
	runID := b.runToRest(planOf(t, sub, otherLookup), nil)
	expect(t, "status", b.status(runID), store.RunWaiting)
	expectFailedShown(b, runID, subScreen)
}

// @obligation AC-49
func TestAnApprovalInsideASubAgentSeesAFailureBeforeTheSubAgent(t *testing.T) {
	b, _ := overHTTP(t)
	b.stub.On("sub."+askPath, workertest.Script{
		Map: func(wire.MapRequest) (wire.MapResponse, error) {
			return wire.MapResponse{Input: refundOf(140.0)}, nil
		},
		Condition: readsRisky(screenPath),
	})
	screenFails(b, screenPath)
	sub := inSub(plainEnd, approvalReading(askPath, "", readsSub))
	runID := b.runToRest(planOf(t, compiledScreen, sub), nil)
	expect(t, "status", b.status(runID), store.RunWaiting)
	expectFailedShown(b, runID, screenPath)
}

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
