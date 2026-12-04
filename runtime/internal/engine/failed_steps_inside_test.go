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
