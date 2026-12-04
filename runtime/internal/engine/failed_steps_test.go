package engine_test

import (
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
