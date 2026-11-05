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
	secondWrite = `{"id":"second","kind":"tool","tool":"other","access":"write"}`
	secondPath  = "second"
	idKey       = "id"
	recipient   = "recipient"
	largeAmount = 99999.0
)

func fortyOrder() map[string]any {
	return map[string]any{totalKey: 40.0}
}

func mapValue(input any) func(wire.MapRequest) (wire.MapResponse, error) {
	return func(wire.MapRequest) (wire.MapResponse, error) {
		return wire.MapResponse{Input: input}, nil
	}
}

// askRoute is one plan taking one route: a false that used to send and now asks.
type askRoute struct {
	name   string
	steps  []string
	script func(b *bench)
	write  string
	words  []string
}

type routeExit struct {
	name string
	act  func(b *bench)
}

func routeExits() []routeExit {
	return []routeExit{
		{"a decline", func(b *bench) {
			b.answer(pendingApproval(b).ID, store.Answer{By: approverName, Decision: store.ApprovalDeclined})
		}},
		{"an expiry", func(b *bench) {
			pass(twoDays + 1)
			b.sweep()
		}},
	}
}

// expectAskThenNothing shows the new approval.requested from the stream, then each exit with no execute on the write.
func expectAskThenNothing(t *testing.T, route askRoute) {
	t.Helper()
	for _, exit := range routeExits() {
		t.Run(route.name+", then "+exit.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				t := b.t
				route.script(b)
				runID := b.runToRest(planOf(t, route.steps...), nil)
				reason := reasonOnTheRequest(b, runID)
				for _, part := range route.words {
					if !strings.Contains(reason, part) {
						t.Errorf("got %q, want it to name %s", reason, part)
					}
				}
				expect(t, "skips", len(named(b.events(runID), events.NameApprovalSkipped)), 0)
				expect(t, "sends before the exit", len(b.stub.CallsTo(workertest.EndpointExecute, route.write)), 0)
				exit.act(b)
				expect(t, "sends after the exit", len(b.stub.CallsTo(workertest.EndpointExecute, route.write)), 0)
				expect(t, "run status", b.status(runID), store.RunStopped)
				b.expectValidStream(runID)
			})
		})
	}
}

// writeRoute takes a false on the order with this check, mapping the write to what is given.
func writeRoute(name, check string, order, sent map[string]any, words ...string) askRoute {
	return askRoute{
		name:  name,
		steps: []string{checkedOrder, checkedAsk(check), checkedWrite},
		script: func(b *bench) {
			falseFromTheWorker(b, order, sent)
		},
		write: refundPath,
		words: words,
	}
}

func amountOf(value any) map[string]any {
	return map[string]any{amountKey: value}
}

// expectSkipStands shows the route still skips and sends once when each value of the write is in the context.
func expectSkipStands(t *testing.T, route askRoute) {
	t.Helper()
	t.Run(route.name+", seen", func(t *testing.T) {
		inBubble(t, func(b *bench) {
			t := b.t
			route.script(b)
			runID := b.runToRest(planOf(t, route.steps...), nil)
			expect(t, "run status", b.status(runID), store.RunCompleted)
			expect(t, "requests", len(named(b.events(runID), events.NameApprovalRequested)), 0)
			expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, route.write)), 1)
		})
	})
}

// @obligation AC-29
func TestRouteR1LowerOpsStrictOpsAndABareBooleanAskOnAnUnseenValue(t *testing.T) {
	boolean := `{"read":"order.total","op":"===","value":true}`
	notForty := `{"read":"order.total","op":"!==","value":40}`
	flag := map[string]any{totalKey: false}
	cases := []struct {
		name  string
		check string
		order map[string]any
	}{
		{"under", checkOf("<", 10), fortyOrder()},
		{"at most", checkOf("<=", 10), fortyOrder()},
		{"strict same", checkOf("===", 41), fortyOrder()},
		{"strict not same", notForty, fortyOrder()},
		{"a bare boolean", boolean, flag},
	}
	for _, tc := range cases {
		expectAskThenNothing(t, writeRoute(tc.name, tc.check, tc.order, amountOf(largeAmount), amountKey, "99999"))
		seen := map[string]any{totalKey: tc.order[totalKey], "limit": largeAmount}
		expectSkipStands(t, writeRoute(tc.name, tc.check, seen, amountOf(largeAmount)))
	}
}

// @obligation AC-29 AC-30
func TestRouteR2ANumberHeldAsTextAsksWhenUnseenAndIsNeverParsed(t *testing.T) {
	forms := []string{"100", "99999", "99999.5", "1e5", " 99999", "0x10", "Inf", "NaN", "99,999", "$99999", "A-1001"}
	check := checkOf(">", 100)
	for _, form := range forms {
		expectAskThenNothing(t, writeRoute(form, check, fortyOrder(), amountOf(form), amountKey))
		seen := map[string]any{totalKey: 40.0, "ref": form}
		expectSkipStands(t, writeRoute(form, check, seen, amountOf(form)))
	}
}

// @obligation AC-29
func TestRouteR3AnotherOrderIDOrRecipientAsks(t *testing.T) {
	order := map[string]any{totalKey: 40.0, idKey: "A-1002", recipient: "n@x.example"}
	check := checkOf(">", 100)
	cases := []struct {
		name string
		sent map[string]any
		word string
	}{
		{"another order id", map[string]any{orderKey: "A-9999", amountKey: 40.0}, orderKey},
		{"another recipient", map[string]any{recipient: "other@x.example", amountKey: 40.0}, recipient},
	}
	for _, tc := range cases {
		expectAskThenNothing(t, writeRoute(tc.name, check, order, tc.sent, tc.word))
	}
	expectSkipStands(t, writeRoute("the same order", check, order, map[string]any{orderKey: "A-1002", amountKey: 40.0}))
}

// @obligation AC-29
func TestRouteR4ANumberUnderTheLineAsksWhenUnseen(t *testing.T) {
	check := checkOf(">", 100)
	cases := []struct {
		name string
		sent map[string]any
		word string
	}{
		{"99 under 100", amountOf(99.0), amountKey},
		{"deep in the write", map[string]any{"items": []any{map[string]any{amountKey: 99.0}}}, "items.0.amount"},
	}
	for _, tc := range cases {
		expectAskThenNothing(t, writeRoute(tc.name, check, fortyOrder(), tc.sent, tc.word, "99"))
	}
}

// @obligation AC-29
func TestRouteR6AConditionWithNoBindsAsksOnAFalse(t *testing.T) {
	cases := []struct {
		name string
		ask  string
	}{
		{"an upper check", checkedAsk(checkOf(">", 100))},
		{"a lower check", checkedAsk(checkOf("<", 10))},
	}
	for _, tc := range cases {
		unbound := strings.Replace(tc.ask, `,"binds":"refund"`, "", 1)
		expectAskThenNothing(t, askRoute{
			name:  tc.name,
			steps: []string{checkedOrder, unbound, checkedWrite},
			script: func(b *bench) {
				falseFromTheWorker(b, fortyOrder(), amountOf(largeAmount))
			},
			write: refundPath,
			words: []string{"binds no write"},
		})
	}
}

// @obligation AC-29
func TestRouteNegativeAmountAsksWhetherSeenOrNot(t *testing.T) {
	check := checkOf(">", 100)
	cases := []struct {
		name  string
		order map[string]any
	}{
		{"unseen", fortyOrder()},
		{"seen", map[string]any{totalKey: 40.0, "credit": -99999.0}},
	}
	want := "the write's amount is -99999, which is below zero"
	for _, tc := range cases {
		expectAskThenNothing(t, writeRoute(tc.name, check, tc.order, amountOf(-99999.0), want))
	}
}

// expectRefused shows the new approval.refused from the stream, naming the parts, with no execute on the path.
func expectRefused(b *bench, runID, path string, words ...string) {
	b.t.Helper()
	found := named(b.events(runID), events.NameApprovalRefused)
	if len(found) != 1 {
		b.t.Fatalf("got %d approval.refused, want 1", len(found))
	}
	reason, _ := found[0].Value[reasonWord].(string)
	for _, part := range words {
		if !strings.Contains(reason, part) {
			b.t.Errorf("got %q, want it to name %s", reason, part)
		}
	}
	expect(b.t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, path)), 0)
	expect(b.t, "the run", b.status(runID), store.RunFailed)
	b.expectValidStream(runID)
}

const reasonWord = "reason"

// @obligation AC-29
func TestRouteR7ASecondWriteOverTheLineOfAnEarlierSkipIsRefused(t *testing.T) {
	cases := []struct {
		name string
		sent any
		word string
	}{
		{"a number", amountOf(largeAmount), "amount"},
		{"deep in the write", map[string]any{"items": []any{largeAmount}}, "items.0"},
		{"a whole input that is one number", largeAmount, "whole input"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				falseFromTheWorker(b, fortyOrder(), amountOf(40.0))
				b.stub.On(secondPath, workertest.Script{Map: mapValue(tc.sent)})
				steps := []string{checkedOrder, checkedAsk(checkOf(">", 100)), checkedWrite, secondWrite}
				runID := b.runToRest(planOf(b.t, steps...), nil)
				expect(b.t, "the bound write", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 1)
				expectRefused(b, runID, secondPath, askPath, tc.word, "99999", "order.total > 100")
			})
		})
	}
}

// @obligation AC-29
func TestRouteR7LeavesAWriteAPersonClearedAndAWriteAheadOfTheApproval(t *testing.T) {
	inBubble(t, func(b *bench) {
		falseFromTheWorker(b, map[string]any{totalKey: 140.0}, amountOf(40.0))
		b.stub.On(askPath, workertest.Script{Map: mapTo(amountOf(40.0))})
		b.stub.On(secondPath, workertest.Script{Map: mapTo(amountOf(largeAmount))})
		runID := b.runToRest(planOf(b.t, checkedOrder, checkedAsk(checkOf(">", 100)), checkedWrite, secondWrite), nil)
		b.answer(pendingApproval(b).ID, approveWith(nil))
		expect(b.t, "after a person's answer", b.status(runID), store.RunCompleted)
		expect(b.t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, secondPath)), 1)
	})
	inBubble(t, func(b *bench) {
		falseFromTheWorker(b, fortyOrder(), amountOf(40.0))
		b.stub.On(secondPath, workertest.Script{Map: mapTo(amountOf(largeAmount))})
		runID := b.runToRest(planOf(b.t, checkedOrder, secondWrite, checkedAsk(checkOf(">", 100)), checkedWrite), nil)
		expect(b.t, "ahead of the skip", b.status(runID), store.RunCompleted)
		expect(b.t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, secondPath)), 1)
	})
}

// @obligation AC-29
func TestRouteR8AReadFallbackOverTheLineOfASkipIsStoppedWithAStatedFailure(t *testing.T) {
	cases := []struct {
		name string
		sent map[string]any
		word string
	}{
		{"cents over the line", map[string]any{amountKey: 40.0, centsKey: 9999900.0}, centsKey},
		{"its amount over the line", amountOf(500.0), amountKey},
	}
	readFallback := strings.Replace(boundWrite, `"tool":"manual-refund","access":"write"`,
		`"tool":"look","access":"read"`, 1)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				b.stub.On("order", outputs(fortyOrder()))
				b.stub.On(askPath, workertest.Script{Condition: conditionFalse()})
				b.stub.On(refundPath, workertest.Script{Map: mapTo(amountOf(40.0)), Execute: providerFails})
				b.stub.On(manualPath, workertest.Script{Map: mapTo(tc.sent)})
				runID := b.runToRest(planOf(b.t, checkedOrder, checkedAsk(checkOf(">", 100)), readFallback), nil)
				expectRefused(b, runID, manualPath, askPath, tc.word, "order.total > 100")
			})
		})
	}
}

func parallelGroup(steps ...string) string {
	return `{"id":"g","kind":"parallel","steps":[` + strings.Join(steps, ",") + `]}`
}

// @obligation AC-29
func TestRouteParallelSiblingIsHeldByPlanOrder(t *testing.T) {
	ask := checkedAsk(checkOf(">", 100))
	nested := `{"id":"h","kind":"sequence","steps":[` + secondWrite + `]}`
	cases := []struct {
		name  string
		steps []string
		write string
	}{
		{"a sibling ahead of the approval", []string{parallelGroup(secondWrite, ask), checkedWrite}, "g.second"},
		{"a sibling after the approval", []string{parallelGroup(ask, secondWrite), checkedWrite}, "g.second"},
		{"a sibling in its own sequence", []string{parallelGroup(ask, nested), checkedWrite}, "g.h.second"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				b.stub.On("order", outputs(fortyOrder()))
				b.stub.On("g.large", workertest.Script{Condition: conditionFalse()})
				b.stub.On(refundPath, workertest.Script{Map: mapTo(amountOf(40.0))})
				b.stub.On(tc.write, workertest.Script{Map: mapTo(amountOf(largeAmount))})
				runID := b.runToRest(planOf(b.t, append([]string{checkedOrder}, tc.steps...)...), nil)
				expectRefused(b, runID, tc.write, "g.large", amountKey, "99999", "order.total > 100")
				expect(b.t, "the bound write after the group", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
			})
		})
	}
}

// The shape a prototype reading saved results let out in 7 of 40 runs: the bound write runs beside the approval too.
// @obligation AC-29 AC-33
func TestRouteParallelSiblingStaysHeldOverFortyRuns(t *testing.T) {
	ask := checkedAsk(checkOf(">", 100))
	shape := parallelGroup(secondWrite, ask, checkedWrite)
	sent := 0
	for range parallelRuns {
		inBubble(t, func(b *bench) {
			b.stub.On("order", outputs(fortyOrder()))
			b.stub.On("g.large", workertest.Script{Condition: conditionFalse()})
			b.stub.On("g.refund", workertest.Script{Map: mapTo(amountOf(40.0))})
			b.stub.On("g.second", workertest.Script{Map: mapTo(amountOf(largeAmount))})
			runID := b.runToRest(planOf(b.t, checkedOrder, shape), nil)
			sent += len(b.stub.CallsTo(workertest.EndpointExecute, "g.second"))
			expect(b.t, "the run", b.status(runID), store.RunFailed)
		})
	}
	expect(t, "sends over forty runs", sent, 0)
}

// @obligation AC-29
func TestRouteParallelSiblingIsHeldWhileAPersonHasNotAnswered(t *testing.T) {
	inBubble(t, func(b *bench) {
		b.stub.On("order", outputs(map[string]any{totalKey: 140.0}))
		b.stub.On("g.large", workertest.Script{
			Condition: func(wire.ConditionRequest) (wire.ConditionResponse, error) {
				return wire.ConditionResponse{Result: true}, nil
			},
			Map: mapTo(amountOf(40.0)),
		})
		b.stub.On(refundPath, workertest.Script{Map: mapTo(amountOf(40.0))})
		b.stub.On("g.second", workertest.Script{Map: mapTo(amountOf(largeAmount))})
		ask := checkedAsk(checkOf(">", 100))
		runID := b.runToRest(planOf(b.t, checkedOrder, parallelGroup(secondWrite, ask), checkedWrite), nil)
		expectRefused(b, runID, "g.second", "has no answer from a person yet", amountKey)
	})
}

const parallelRuns = 40
