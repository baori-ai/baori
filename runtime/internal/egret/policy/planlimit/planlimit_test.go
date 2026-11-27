package planlimit

import (
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// named is a policy naming n environments under a plan limit, with no limits when limit is 0.
func named(n int, limit int64) contract.TrustPolicy {
	policy := contract.TrustPolicy{Environments: map[string]contract.TrustPolicyEnvironmentsValue{}}
	for i := range n {
		policy.Environments[string(rune('a'+i))+"-env"] = contract.TrustPolicyEnvironmentsValue{}
	}
	if limit > 0 {
		policy.Limits = &contract.TrustPolicyLimits{MaxEnvironments: limit}
	}
	return policy
}

// @obligation UE-20
// TestUE20APolicyOverItsLimitIsRefusedWithItsOwnNumber proves a policy naming more environments than its limit is
// refused with plan-limit-environments as a named refusal whose sentence carries the policy's number.
func TestUE20APolicyOverItsLimitIsRefusedWithItsOwnNumber(t *testing.T) {
	for _, limit := range []int64{1, 3, 12} {
		err := Check(named(13, limit))
		sentence, ok := SentenceOf(err)
		if !ok || sentence != chain.PlanLimitSentence(limit) {
			t.Fatalf("got %q, want the sentence for %d", sentence, limit)
		}
		var refusal egret.Refusal
		if !errors.As(err, &refusal) || refusal.Code != chain.CodePlanLimitEnvironments || err.Error() != refusal.Code {
			t.Fatalf("got %v, want a named refusal", err)
		}
	}
}

// @obligation UE-20
// TestUE20APolicyWithinItsLimitIsKept proves exactly the limit is kept, a policy with no limits is unlimited and an
// error that is not a plan limit has no sentence.
func TestUE20APolicyWithinItsLimitIsKept(t *testing.T) {
	if Check(named(3, 3)) != nil || Check(named(9, 0)) != nil || Environments(named(4, 0)) != 4 {
		t.Fatal("got a policy within its limit refused, or the environments miscounted")
	}
	if _, ok := SentenceOf(errors.New("other")); ok {
		t.Fatal("got a sentence for an error that is not a plan limit")
	}
}
