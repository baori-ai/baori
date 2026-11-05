package engine_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	noCheckSentence = "the guard could not confirm the worker's false, as this condition has no check it can read"
	reasonKey       = "baori.falseNotTrusted"
	checkedOrder    = `{"id":"order","kind":"code"}`
	checkedWrite    = `{"id":"refund","kind":"tool","tool":"issue-refund","access":"write"}`
	underCase       = "under"
)

// checkedAsk is an approval on order.total with the given check text, or none when it is empty.
func checkedAsk(check string) string {
	condition := `"condition":{"reads":["order.total"],"label":"when over the line"`
	if check != "" {
		condition += `,"check":` + check
	}
	return `{"id":"large","kind":"approval","approvers":["lead"],"via":{"email":true},"canChange":["amount"],` +
		condition + `},"within":"2d","binds":"refund"}`
}

// falseFromTheWorker scripts a worker whose condition answers false whatever the order holds.
func falseFromTheWorker(b *bench, order any, sent map[string]any) {
	b.stub.On("order", outputs(order))
	b.stub.On(askPath, workertest.Script{Condition: conditionFalse(), Map: mapTo(map[string]any{amountKey: 40.0})})
	b.stub.On(refundPath, workertest.Script{Map: mapTo(sent)})
}

func checkOf(op string, value any) string {
	return fmt.Sprintf(`{"read":"order.total","op":%q,"value":%s}`, op, checkValue(value))
}

func checkValue(value any) string {
	switch typed := value.(type) {
	case string:
		return fmt.Sprintf("%q", typed)
	case nil:
		return "null"
	default:
		return fmt.Sprint(typed)
	}
}

// outcomeOf says what the guard did with the worker's false, on one order and one check.
func outcomeOf(b *bench, order any, check string) string {
	b.t.Helper()
	falseFromTheWorker(b, order, map[string]any{amountKey: 1.0})
	seen := map[string]any{amountKey: 1.0}
	return b.status(b.runToRest(planOf(b.t, checkedOrder, checkedAsk(check), checkedWrite), seen))
}

func TestTheGuardsOwnCheckDecidesWhetherAFalseSkips(t *testing.T) {
	skips, asks := store.RunCompleted, store.RunWaiting
	cases := []struct {
		name  string
		order any
		check string
		want  string
	}{
		{"40 under 100", map[string]any{totalKey: 40.0}, checkOf(">", 100), skips},
		{"exactly 100 under >", map[string]any{totalKey: 100.0}, checkOf(">", 100), skips},
		{"exactly 100 under >=", map[string]any{totalKey: 100.0}, checkOf(">=", 100), asks},
		{"exactly 1000 under > 1000", map[string]any{totalKey: 1000.0}, checkOf(">", 1000), skips},
		{"a little above", map[string]any{totalKey: 100.01}, checkOf(">", 100), asks},
		{"held as text", map[string]any{totalKey: "40"}, checkOf(">", 100), asks},
		{"null", map[string]any{totalKey: nil}, checkOf(">", 100), asks},
		{"absent at the last segment", map[string]any{"elsewhere": 1.0}, checkOf(">", 100), asks},
		{"absent at the first segment", "plain text", checkOf(">", 100), asks},
		{underCase, map[string]any{totalKey: 40.0}, checkOf("<", 10), skips},
		{"under, true", map[string]any{totalKey: 4.0}, checkOf("<", 10), asks},
		{"at most", map[string]any{totalKey: 40.0}, checkOf("<=", 10), skips},
		{"at most, true", map[string]any{totalKey: 10.0}, checkOf("<=", 10), asks},
		{"strict same, other value", map[string]any{totalKey: 40.0}, checkOf("===", 41), skips},
		{"strict same, same value", map[string]any{totalKey: 40.0}, checkOf("===", 40), asks},
		{"strict same, other type", map[string]any{totalKey: "40"}, checkOf("===", 40), skips},
		{"strict not same, same value", map[string]any{totalKey: "a"}, checkOf("!==", "a"), skips},
		{"strict not same, other value", map[string]any{totalKey: "a"}, checkOf("!==", "b"), asks},
		{"strict same, null against null", map[string]any{totalKey: nil}, checkOf("===", nil), asks},
		{"strict same, true against false", map[string]any{totalKey: true}, checkOf("===", false), skips},
		{"strict same, object", map[string]any{totalKey: map[string]any{"a": 1.0}}, checkOf("===", 1), skips},
		{"an ordered op on a string value", map[string]any{totalKey: 40.0}, checkOf(">", "a"), asks},
		{"an op outside the six", map[string]any{totalKey: 40.0}, checkOf("~", 1), asks},
		{"no check", map[string]any{totalKey: 40.0}, "", asks},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				expect(b.t, "status", outcomeOf(b, tc.order, tc.check), tc.want)
			})
		})
	}
}

func TestNumbersCompareByValueWhateverGoTypeHoldsThem(t *testing.T) {
	inBubble(t, func(b *bench) {
		b.stub.On("order", outputs(map[string]any{totalKey: int64(40)}))
		b.stub.On(askPath, workertest.Script{Condition: conditionFalse()})
		b.stub.On(refundPath, workertest.Script{Map: mapTo(map[string]any{amountKey: 1.0})})
		seen := map[string]any{amountKey: int64(1)}
		runID := b.runToRest(planOf(b.t, checkedOrder, checkedAsk(checkOf(">", 100)), checkedWrite), seen)
		expect(b.t, "an int beside a float", b.status(runID), store.RunCompleted)
	})
}

func reasonOnTheRequest(b *bench, runID string) string {
	b.t.Helper()
	requested := named(b.events(runID), events.NameApprovalRequested)
	if len(requested) != 1 {
		b.t.Fatalf("got %d approval.requested, want 1", len(requested))
	}
	shows, _ := requested[0].Value["shows"].(map[string]any)
	reason, _ := shows[reasonKey].(string)
	return reason
}

type distrustCase struct {
	name  string
	order any
	check string
	sent  map[string]any
	want  string
}

func distrustCases() []distrustCase {
	over := checkOf(">", 100)
	return []distrustCase{
		{
			"a disagreement names the read, its value and the check",
			map[string]any{totalKey: 140.0},
			over,
			map[string]any{amountKey: 1.0},
			"the worker answered false, but order.total is 140, so the guard reads order.total > 100 as true",
		},
		{"no check", map[string]any{totalKey: 40.0}, "", map[string]any{amountKey: 1.0}, noCheckSentence},
		{
			"cannot tell names the read",
			map[string]any{"elsewhere": 1.0},
			over,
			map[string]any{amountKey: 1.0},
			"the guard could not tell from order.total whether the worker's false is right",
		},
		{
			"a line crossing names the field, the value and the line",
			map[string]any{totalKey: 40.0},
			over,
			map[string]any{amountKey: 99999.0},
			"the write's amount is 99999, which crosses the line of order.total > 100",
		},
		{
			"a nested number crossing names where it is",
			map[string]any{totalKey: 40.0},
			over,
			map[string]any{"lines": []any{map[string]any{amountKey: 1.0}, map[string]any{amountKey: 500.0}}},
			"the write's lines.1.amount is 500, which crosses the line of order.total > 100",
		},
	}
}

func TestEveryKindOfDistrustHasItsOwnSentence(t *testing.T) {
	for _, tc := range distrustCases() {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				t := b.t
				falseFromTheWorker(b, tc.order, tc.sent)
				runID := b.runToRest(planOf(t, checkedOrder, checkedAsk(tc.check), checkedWrite), nil)
				expect(t, "the run asks", b.status(runID), store.RunWaiting)
				expect(t, "the reason shown", reasonOnTheRequest(b, runID), tc.want)
				approval := pendingApproval(b)
				expect(t, "the reason kept", approval.FalseNotTrusted, tc.want)
				if text := outboxTexts(b, askPath)[0]; !strings.Contains(text, tc.want) {
					t.Errorf("got %q, want the reason in the message", text)
				}
				b.expectValidStream(runID)
				expectReasonKeptFromTheWorker(b, approval, tc.want)
			})
		})
	}
}

// expectReasonKeptFromTheWorker holds the reason out of the shows, what was proposed and every request the worker saw.
func expectReasonKeptFromTheWorker(b *bench, approval store.Approval, reason string) {
	b.t.Helper()
	if strings.Contains(asText(b.t, approval.Shows), reason) || strings.Contains(asText(b.t, approval.Proposed), reason) {
		b.t.Errorf("the reason reached what is approved: %+v", approval)
	}
	b.answer(approval.ID, store.Answer{By: "a", Decision: store.ApprovalApproved})
	for _, call := range b.stub.Calls() {
		if strings.Contains(string(call.Raw), "alseNotTrusted") || strings.Contains(string(call.Raw), reason) {
			b.t.Errorf("the worker was sent the reason at %s %s", call.Endpoint, call.Path)
		}
	}
}

func TestOutsideContentBehindAnAgreeingFalseAsks(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		untrusted := `{"id":"order","kind":"code","untrusted":true}`
		falseFromTheWorker(b, map[string]any{totalKey: 40.0}, map[string]any{amountKey: 1.0})
		runID := b.runToRest(planOf(t, untrusted, checkedAsk(checkOf(">", 100)), checkedWrite), nil)
		expect(t, "status", b.status(runID), store.RunWaiting)
		expect(t, "reason", reasonOnTheRequest(b, runID),
			"order.total holds outside content, so the guard does not rely on the worker's false")
	})
}

func TestTheLineHoldsEveryNumberInTheBoundWrite(t *testing.T) {
	cases := []struct {
		name string
		op   string
		sent map[string]any
		want string
	}{
		{"99999 over the line asks", ">", map[string]any{amountKey: 99999.0}, store.RunWaiting},
		{"exactly the line under > skips", ">", map[string]any{amountKey: 100.0}, store.RunCompleted},
		{"exactly the line under >= asks", ">=", map[string]any{amountKey: 100.0}, store.RunWaiting},
		{"an unseen amount as text asks", ">", map[string]any{amountKey: "99999"}, store.RunWaiting},
		{"an unseen number under the line asks", ">", map[string]any{amountKey: 99.0}, store.RunWaiting},
		{"an unrelated number asks, a cost accepted", ">", map[string]any{"units": 500.0}, store.RunWaiting},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				falseFromTheWorker(b, map[string]any{totalKey: 40.0, "limit": 100.0}, tc.sent)
				runID := b.runToRest(planOf(b.t, checkedOrder, checkedAsk(checkOf(tc.op, 100)), checkedWrite), nil)
				expect(b.t, "status", b.status(runID), tc.want)
			})
		})
	}
}

func TestALowerOpHasNoLineToHold(t *testing.T) {
	inBubble(t, func(b *bench) {
		falseFromTheWorker(b, map[string]any{totalKey: 40.0}, map[string]any{amountKey: 99999.0})
		runID := b.runToRest(planOf(b.t, checkedOrder, checkedAsk(checkOf("<", 10)), checkedWrite), nil)
		expect(b.t, "the value-seen rule holds it", b.status(runID), store.RunWaiting)
		expect(b.t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
	})
}

type raisedExit struct {
	name       string
	answer     *store.Answer
	wantStatus string
	wantSends  int
	wantAmount any
}

func raisedExits() []raisedExit {
	return []raisedExit{
		{
			"approved sends the bound input", &store.Answer{By: "a", Decision: store.ApprovalApproved},
			store.RunCompleted, 1, 500.0,
		},
		{"approved with a lower amount sends that", &store.Answer{
			By: "a", Decision: store.ApprovalApproved, Change: map[string]any{amountKey: 120.0},
		}, store.RunCompleted, 1, 120.0},
		{
			"declined stops with no send", &store.Answer{By: "a", Decision: store.ApprovalDeclined},
			store.RunStopped, 0, nil,
		},
		{"unanswered expires with no send", nil, store.RunStopped, 0, nil},
	}
}

func scriptDisagreement(b *bench) {
	b.stub.On("order", outputs(map[string]any{totalKey: 140.0}))
	b.stub.On(askPath, workertest.Script{
		Condition: conditionFalse(), Map: mapTo(map[string]any{amountKey: 500.0}),
	})
	b.stub.On(refundPath, workertest.Script{Map: func(req wire.MapRequest) (wire.MapResponse, error) {
		shown, _ := req.Context[askPath].(map[string]any)
		return wire.MapResponse{Input: map[string]any{amountKey: shown[amountKey]}}, nil
	}})
}

func TestAnApprovalRaisedByADisagreementHasTheOrdinaryExits(t *testing.T) {
	for _, exit := range raisedExits() {
		t.Run(exit.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				t := b.t
				scriptDisagreement(b)
				runID := b.runToRest(planOf(t, checkedOrder, checkedAsk(checkOf(">", 100)), checkedWrite), nil)
				if exit.answer != nil {
					b.answer(pendingApproval(b).ID, *exit.answer)
				} else {
					pass(twoDays)
					b.sweep()
				}
				expect(t, "status", b.status(runID), exit.wantStatus)
				calls := b.stub.CallsTo(workertest.EndpointExecute, refundPath)
				expect(t, "sends", len(calls), exit.wantSends)
				if exit.wantSends == 1 {
					input, _ := calls[0].Input.(map[string]any)
					expect(t, "amount", input[amountKey], exit.wantAmount)
				}
			})
		})
	}
}

func TestAGateAndAStepConditionStayAsTheyAre(t *testing.T) {
	inBubble(t, func(b *bench) {
		step := `{"id":"maybe","kind":"code","condition":{"reads":["order.total"]}}`
		b.stub.On("maybe", workertest.Script{Condition: conditionFalse()})
		runID := b.runToRest(planOf(b.t, step), nil)
		expect(b.t, "a step's false skips with no check", b.status(runID), store.RunCompleted)
	})
}
