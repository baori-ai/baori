package engine_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	expressKey = "express"
	usdCode    = "USD"
	laterPath  = "second"
	firstAsk   = `{"id":"large","kind":"approval","approvers":["lead"],"via":{"email":true},` +
		`"canChange":["currency","amount","note","express"],"binds":"refund"}`
	secondAsk = `{"id":"second","kind":"approval","approvers":["finance"],"via":{"email":true},` +
		`"condition":{"reads":["large.currency"],"label":"when the currency is not EUR"},"binds":"refund"}`
	plainRefund = `{"id":"refund","kind":"tool","tool":"issue-refund","access":"write"}`
)

func proposal() map[string]any {
	return map[string]any{orderKey: "1042", amountKey: 140.0, currencyKey: fakeEUR, noteKey: "", expressKey: false}
}

func scriptTwoApprovals(b *bench, secondHolds func(map[string]any) bool) {
	shows := func(wire.MapRequest) (wire.MapResponse, error) { return wire.MapResponse{Input: proposal()}, nil }
	b.stub.On(askPath, workertest.Script{Map: shows})
	b.stub.On(laterPath, workertest.Script{
		Map: shows,
		Condition: func(req wire.ConditionRequest) (wire.ConditionResponse, error) {
			first, _ := req.Context[askPath].(map[string]any)
			return wire.ConditionResponse{Result: secondHolds(first)}, nil
		},
	})
	b.stub.On(refundPath, workertest.Script{Map: func(req wire.MapRequest) (wire.MapResponse, error) {
		input := proposal()
		if first, isObject := req.Context[askPath].(map[string]any); isObject {
			for _, name := range []string{currencyKey, amountKey, noteKey, expressKey} {
				input[name] = first[name]
			}
		}
		return wire.MapResponse{Input: input}, nil
	}})
}

func pendingAt(b *bench, path string) (store.Approval, bool) {
	b.t.Helper()
	pending, err := b.store.PendingApprovals()
	if err != nil {
		b.t.Fatalf("listing approvals: %v", err)
	}
	for _, approval := range pending {
		if approval.Path == path {
			return approval, true
		}
	}
	return store.Approval{}, false
}

// TD-01M6JMVC1N, AC-11: before the fix the second approval read the old currency, was skipped, and the write went out
// in another currency on one approver.
func TestAC11ACurrencyChangedOnOneApprovalAsksTheLaterConditionedApprovalAndTheWriteWaits(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		scriptTwoApprovals(b, func(map[string]any) bool { return false })
		runID := b.runToRest(planOf(t, firstAsk, secondAsk, plainRefund), nil)
		b.answer(pendingApproval(b).ID, approveWith(map[string]any{currencyKey: usdCode}))
		second, asked := pendingAt(b, laterPath)
		if !asked {
			t.Fatal("the second approval was not asked")
		}
		if !strings.Contains(second.FalseNotTrusted, "changed currency, which has no order") {
			t.Errorf("got %q, want the reason it was asked", second.FalseNotTrusted)
		}
		expect(t, "condition calls", len(b.stub.CallsTo(workertest.EndpointCondition, laterPath)), 0)
		expect(t, "sends while waiting", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
		b.answer(second.ID, store.Answer{By: "omar", Decision: store.ApprovalApproved, Via: emailField, Revision: 1})
		expect(t, "run status", b.status(runID), store.RunCompleted)
		sent := b.stub.CallsTo(workertest.EndpointExecute, refundPath)
		if len(sent) != 1 {
			t.Fatalf("got %d sends, want 1", len(sent))
		}
	})
}

func TestAC12EachChangeIsLimitedOrAsksTheLaterApprovalAndALaterConditionSeesIt(t *testing.T) {
	unordered := []struct {
		name   string
		change map[string]any
	}{
		{"text with no digit", map[string]any{currencyKey: usdCode}},
		{"empty text", map[string]any{noteKey: "wire it"}},
		{"a boolean", map[string]any{expressKey: true}},
	}
	for _, tc := range unordered {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				scriptTwoApprovals(b, func(map[string]any) bool { return false })
				b.runToRest(planOf(b.t, firstAsk, secondAsk, plainRefund), nil)
				b.answer(pendingApproval(b).ID, approveWith(tc.change))
				if _, asked := pendingAt(b, laterPath); !asked {
					b.t.Error("the second approval was not asked")
				}
			})
		})
	}
	t.Run("a number is limited and a later condition sees the change", func(t *testing.T) {
		inBubble(t, func(b *bench) {
			t := b.t
			seen := []any{}
			scriptTwoApprovals(b, func(first map[string]any) bool {
				seen = append(seen, first[amountKey])
				return first[amountKey] != 80.0
			})
			b.runToRest(planOf(t, firstAsk, secondAsk, plainRefund), nil)
			raise := approveWith(map[string]any{amountKey: 200.0})
			if _, err := b.engine.Answer(pendingApproval(b).ID, raise); !errors.Is(err, store.ErrRaised) {
				t.Errorf("got %v, want a raise past the proposal refused", err)
			}
			b.answer(pendingApproval(b).ID, approveWith(map[string]any{amountKey: 80.0}))
			if len(seen) != 1 || seen[0] != 80.0 {
				t.Errorf("got %v, want the later condition to see 80", seen)
			}
		})
	})
}
