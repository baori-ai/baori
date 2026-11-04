package engine_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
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
		`"condition":{"reads":["` + strings.Join(reads, `","`) + `"],"label":"when screen risky"},` +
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
func TestAConditionReadingAFailedOptionalStepAsksAPersonBeforeAnythingIsSent(t *testing.T) {
	for _, read := range []string{readsScreen, screenPath} {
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
	for _, read := range []string{readsScreen, screenPath} {
		t.Run(read, func(t *testing.T) {
			b, _ := overHTTP(t)
			scriptFragment(b, screenPath)
			b.stub.On(screenPath, outputs(map[string]any{"risky": false}))
			runID := b.runToRest(planOf(t, compiledScreen, largeReading(read), compiledPay), fragmentInput())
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
func TestAConditionReadingNoFailedStepBehavesAsBefore(t *testing.T) {
	cases := []struct{ name, first, read string }{
		{"another step", compiledScreen, orderTotalRead},
		{"a key that only starts the same", compiledScreen, "screens.risky"},
		{
			"a step whose fallback answered",
			`{"id":"screen","orUse":` + backupStep + `,` + compiledTool + compiledRetry + `}`, readsScreen,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b, _ := overHTTP(t)
			scriptFragment(b, "healthy")
			screenFails(b, screenPath)
			runID := b.runToRest(planOf(t, tc.first, largeReading(tc.read), compiledPay), fragmentInput())
			expect(t, "approval", b.stepResult(runID, askPath).Status, events.StatusSkipped)
			expect(t, "approval.skipped events", len(named(b.events(runID), events.NameApprovalSkipped)), 1)
			expect(t, "sends", paySends(b), 1)
			expect(t, "final status", b.status(runID), store.RunCompleted)
		})
	}
}

func inSub(ending string, steps ...string) string {
	return subAgent(ending, strings.Join(steps, ","))
}

func failedInsideCases() []struct {
	name, step, failing, read, shown string
} {
	optionalGroup := func(kind string, steps ...string) string {
		return fmt.Sprintf(`{"id":"lookups","kind":%q,"optional":true,"steps":[%s]}`, kind, strings.Join(steps, ","))
	}
	return []struct {
		name, step, failing, read, shown string
	}{
		{"continue", continuedScreen, screenPath, readsScreen, screenPath},
		{
			"a fallback that failed too",
			`{"id":"screen","orUse":{"id":"backup","kind":"code","optional":true},` + compiledTool + compiledRetry + `}`,
			screenPath + "," + fallbackPath, readsScreen, fallbackPath,
		},
		{"an optional child", lookups(compiledScreen, otherLookup), lookupsScreen, readsScreen, lookupsScreen},
		{
			"a required child of an optional parallel",
			optionalGroup("parallel", requiredScreen, otherLookup), lookupsScreen, readsScreen, lookupsScreen,
		},
		{
			"the key of the optional parallel",
			optionalGroup("parallel", requiredScreen, otherLookup), lookupsScreen, groupKey, groupKey,
		},
		{
			"the key of a parallel with an optional child",
			lookups(compiledScreen, otherLookup), lookupsScreen, groupKey, lookupsScreen,
		},
		{
			"a child that never ran",
			optionalGroup("sequence", otherLookup, requiredScreen, `{"id":"never","kind":"code"}`),
			lookupsScreen, "never.risky", "lookups.never",
		},
		{"the key of an optional sub-agent", inSub(carriesOn, requiredScreen), subScreen, readsSub, "sub"},
		{"a step inside an optional sub-agent", inSub(carriesOn, requiredScreen), subScreen, readsScreen, subScreen},
		{"a carried failure inside a sub-agent", inSub(plainEnd, compiledScreen), subScreen, readsSub, subScreen},
		{"a nested group", inSub(carriesOn, lookups(compiledScreen)), "sub.lookups.screen", readsSub, "sub.lookups.screen"},
	}
}

// @obligation AC-49
func TestAFailedStepInsideAGroupOrSubAgentIsFoundByItsKey(t *testing.T) {
	for _, tc := range failedInsideCases() {
		t.Run(tc.name, func(t *testing.T) {
			b, _ := overHTTP(t)
			scriptFragment(b, "nothing-reads-this")
			screenFails(b, strings.Split(tc.failing, ",")...)
			runID := b.runToRest(planOf(t, tc.step, largeReading(tc.read), compiledPay), fragmentInput())
			expectAsked(b, runID)
			expectFailedShown(b, runID, tc.shown)
			b.answer(pendingApproval(b).ID, approveWith(nil))
			expect(t, "sends", paySends(b), 1)
			expect(t, "final status", b.status(runID), store.RunCompleted)
		})
	}
}

// @obligation AC-49
func TestAnApprovalInsideASubAgentReadsTheFailureInItsOwnContext(t *testing.T) {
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
func TestReadsThatMayBeIncompleteAreNotTrustedBesideAFailedStep(t *testing.T) {
	partial := strings.Replace(largeReading(orderTotalRead), `"title"`, `"readsPartial":true,"title"`, 1)
	t.Run("a failed step in the context", func(t *testing.T) {
		b, _ := overHTTP(t)
		scriptFragment(b, "healthy")
		screenFails(b, screenPath)
		runID := b.runToRest(planOf(t, compiledScreen, partial, compiledPay), fragmentInput())
		expectAsked(b, runID)
		expectFailedShown(b, runID, screenPath)
	})
	t.Run("nothing failed", func(t *testing.T) {
		b, _ := overHTTP(t)
		scriptFragment(b, "healthy")
		runID := b.runToRest(planOf(t, compiledScreen, partial, compiledPay), fragmentInput())
		expect(t, "approval", b.stepResult(runID, askPath).Status, events.StatusSkipped)
		expect(t, "sends", paySends(b), 1)
	})
	t.Run("the contract has no such field on a condition", func(t *testing.T) {
		onCondition := strings.Replace(largeReading(orderTotalRead), `"condition":{`, `"condition":{"readsPartial":true,`, 1)
		if _, err := plan.Decode(strings.NewReader(planHead + onCondition + `]}`)); err == nil {
			t.Error("a plan with readsPartial on a condition was read, and the contract refuses it")
		}
	})
}

// @obligation AC-49
func TestTheRefundPlanSkipsItsApprovalsWhenOnlyTheCustomerFailed(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		scriptRefund(b, 40)
		b.stub.On("lookups.customer", workertest.Script{
			Map:     mapTo(map[string]any{"id": customerID}),
			Execute: alwaysFails().Execute,
		})
		runID := b.runToRest(refundPlan(t), refundTicket())
		expect(t, "approval.requested events", len(named(b.events(runID), events.NameApprovalRequested)), 0)
		expect(t, "approval.skipped events", len(named(b.events(runID), events.NameApprovalSkipped)), 2)
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 1)
		expect(t, "final status", b.status(runID), store.RunCompleted)
		b.expectValidStream(runID)
	})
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
