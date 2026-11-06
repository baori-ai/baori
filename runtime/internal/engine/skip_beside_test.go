package engine_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	besideAsk    = "g.large"
	besideWrite  = "g.second"
	besideReason = "this write runs beside it with no approval of its own"
)

// besideRoute is one approval a sibling write runs beside, and what that write sends.
type besideRoute struct {
	name  string
	ask   string
	total float64
	sent  any
}

func conditionTrue() func(wire.ConditionRequest) (wire.ConditionResponse, error) {
	return func(wire.ConditionRequest) (wire.ConditionResponse, error) {
		return wire.ConditionResponse{Result: true}, nil
	}
}

func besideRoutes() []besideRoute {
	noCondition := `{"id":"large","kind":"approval","approvers":["lead"],"via":{"email":true},` +
		`"canChange":["amount"],"within":"2d","binds":"refund"}`
	return []besideRoute{
		{"no condition", noCondition, 40.0, amountOf(largeAmount)},
		{"a lower check that is true", checkedAsk(checkOf("<", 100)), 40.0, amountOf(largeAmount)},
		{"a strict check that is true", checkedAsk(checkOf("===", 40)), 40.0, amountOf(largeAmount)},
		{"an upper check, under the line", checkedAsk(checkOf(">", 100)), 140.0, amountOf(99.0)},
		{"an upper check, held as text", checkedAsk(checkOf(">", 100)), 140.0, amountOf("99999")},
	}
}

func (route besideRoute) script(b *bench) {
	b.stub.On("order", outputs(map[string]any{totalKey: route.total}))
	b.stub.On(besideAsk, workertest.Script{Condition: conditionTrue(), Map: mapTo(amountOf(40.0))})
	b.stub.On(refundPath, workertest.Script{Map: mapTo(amountOf(40.0))})
	b.stub.On(besideWrite, workertest.Script{Map: mapValue(route.sent)})
}

func TestAc29RouteAWriteBesideAnUnansweredApprovalIsRefusedWhateverItsCheck(t *testing.T) {
	for _, route := range besideRoutes() {
		t.Run(route.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				route.script(b)
				runID := b.runToRest(planOf(b.t, checkedOrder, parallelGroup(secondWrite, route.ask), checkedWrite), nil)
				expectRefused(b, runID, besideWrite, besideAsk, besideReason)
				expect(b.t, "the bound write after the group", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
			})
		})
	}
}

// awaitRequested waits until the run has asked its approval, so a sibling held until then finds a person being asked.
func awaitRequested(b *bench, runID string) {
	b.t.Helper()
	wake, leave := b.hub.Subscribe(runID)
	defer leave()
	for len(named(b.events(runID), events.NameApprovalRequested)) == 0 {
		<-wake
	}
}

// The sibling's mapping is held until the person has been asked, so the run ends failed with an approval still open,
// and each way that approval then ends still sends nothing.
func TestAc29RouteAWriteBesideAnApprovalStaysUnsentThroughADeclineAndAnExpiry(t *testing.T) {
	for _, route := range besideRoutes() {
		for _, exit := range routeExits() {
			t.Run(route.name+", then "+exit.name, func(t *testing.T) {
				inBubble(t, func(b *bench) {
					route.script(b)
					asked := make(chan struct{})
					b.stub.On(besideWrite, workertest.Script{Map: func(wire.MapRequest) (wire.MapResponse, error) {
						<-asked
						return wire.MapResponse{Input: route.sent}, nil
					}})
					runID := b.start(planOf(b.t, checkedOrder, parallelGroup(secondWrite, route.ask), checkedWrite), nil)
					awaitRequested(b, runID)
					close(asked)
					b.engine.Wait()
					exit.act(b)
					b.engine.Wait()
					expectRefused(b, runID, besideWrite, besideAsk, besideReason)
					expect(b.t, "the bound write", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
				})
			})
		}
	}
}

// failedAsk is an approval that fails at binding its write, with nobody asked, and whose plan carries on past it.
func failedAsk(b *bench, rest string) string {
	b.stub.On("order", outputs(fortyOrder()))
	b.stub.On(askPath, workertest.Script{Condition: conditionFalse()})
	b.stub.On(refundPath, workertest.Script{Map: func(wire.MapRequest) (wire.MapResponse, error) {
		return wire.MapResponse{}, &wire.CallError{Message: brokenMessage}
	}})
	ask := checkedAsk(checkOf(">", 100))
	return ask[:len(ask)-1] + rest + `}`
}

func TestAc29RouteALaterWriteOverTheLineOfAFailedApprovalIsRefused(t *testing.T) {
	inBubble(t, func(b *bench) {
		ask := failedAsk(b, `,"otherwise":{"action":"continue"}`)
		b.stub.On(secondPath, workertest.Script{Map: mapTo(amountOf(largeAmount))})
		runID := b.runToRest(planOf(b.t, checkedOrder, ask, secondWrite, checkedWrite), nil)
		expect(b.t, "the approval", b.stepResult(runID, askPath).Status, events.StatusFailed)
		expect(b.t, "requests", len(named(b.events(runID), events.NameApprovalRequested)), 0)
		expectRefused(b, runID, secondPath, askPath, "failed", amountKey, "99999", "order.total > 100")
	})
}

func TestAc29RouteAFailedApprovalsOwnWriteFallbackOverTheLineIsRefused(t *testing.T) {
	inBubble(t, func(b *bench) {
		fallback := `{"id":"manualRefund","kind":"tool","tool":"manual-refund","access":"write"}`
		ask := failedAsk(b, `,"orUse":`+fallback)
		own := askPath + ".manualRefund"
		b.stub.On(own, workertest.Script{Map: mapTo(amountOf(largeAmount))})
		runID := b.runToRest(planOf(b.t, checkedOrder, ask, checkedWrite), nil)
		expectRefused(b, runID, own, askPath, "failed", amountKey, "99999", "order.total > 100")
	})
}

func TestAc29RouteALaterWriteUnderTheLineOfAFailedApprovalStaysAsItWas(t *testing.T) {
	inBubble(t, func(b *bench) {
		ask := failedAsk(b, `,"otherwise":{"action":"continue"}`)
		b.stub.On(secondPath, workertest.Script{Map: mapTo(amountOf(99.0))})
		b.runToRest(planOf(b.t, checkedOrder, ask, secondWrite, checkedWrite), nil)
		expect(b.t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, secondPath)), 1)
		expect(b.t, "the bound write", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
	})
}

func TestAc29RouteAWriteAfterAnAnsweredApprovalInPlanOrderStaysAsItWas(t *testing.T) {
	route := besideRoutes()[0]
	inBubble(t, func(b *bench) {
		route.script(b)
		b.stub.On(secondPath, workertest.Script{Map: mapTo(amountOf(largeAmount))})
		runID := b.runToRest(planOf(b.t, checkedOrder, parallelGroup(route.ask), secondWrite, checkedWrite), nil)
		b.answer(pendingApproval(b).ID, approveWith(nil))
		expect(b.t, "the run", b.status(runID), store.RunCompleted)
		expect(b.t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, secondPath)), 1)
	})
}
