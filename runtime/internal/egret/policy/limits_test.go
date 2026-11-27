package policy

import (
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/policy/planlimit"
)

// withEnvironments is a change that names n environments under a plan limit (no limits when limit is 0).
func withEnvironments(n int, limit int64) func(*contract.TrustPolicy) {
	return func(p *contract.TrustPolicy) {
		staging := p.Environments["staging"]
		p.Environments = environments{}
		for i := 0; i < n; i++ {
			p.Environments[string(rune('a'+i))+"-env"] = staging
		}
		p.Limits = nil
		if limit > 0 {
			p.Limits = &contract.TrustPolicyLimits{MaxEnvironments: limit}
		}
	}
}

// @obligation UE-20
// @obligation AC-28
// TestUE20PlanLimitsRefuseAFourthEnvironmentUnderMaxThree proves a policy naming four environments under
// max_environments 3 is refused with plan-limit-environments and a sentence that carries the policy's own number,
// that exactly three is accepted, and that no limits is unlimited.
func TestUE20PlanLimitsRefuseAFourthEnvironmentUnderMaxThree(t *testing.T) {
	runOffers(t, basePolicy, []offer{
		{name: "four under three", change: withEnvironments(4, 3), signers: byAB, code: chain.CodePlanLimitEnvironments},
		{name: "exactly three under three", change: withEnvironments(3, 3), signers: byAB},
		{name: "two under three", change: withEnvironments(2, 3), signers: byAB},
		{name: "no limits is unlimited", change: withEnvironments(9, 0), signers: byAB},
		{name: "four under four", change: withEnvironments(4, 4), signers: byAB},
	})
	ring := newRing(t)
	current := currentOf(t, basePolicy(ring))
	next := nextOf(t, current, withEnvironments(4, 3))
	_, err := newChain(t).Accept(current, bundleOf(t, payloadOf(t, next), ring.a, ring.b), at(t, september))
	sentence, ok := planlimit.SentenceOf(err)
	if !ok || sentence != chain.PlanLimitSentence(3) || !strings.Contains(sentence, "3") {
		t.Fatalf("got %q %v, want the sentence with the number 3", sentence, ok)
	}
	var refusal egret.Refusal
	if !errors.As(err, &refusal) || refusal.Code != chain.CodePlanLimitEnvironments {
		t.Fatalf("got %v, want a named refusal", err)
	}
	signers := []string{string(ring.a.entry.KeyID), string(ring.b.entry.KeyID)}
	if _, ok := planlimit.SentenceOf(authorise(current, next, signers, at(t, september))); !ok {
		t.Fatal("got a policy over its limit authorised")
	}
}

// @obligation UE-20
// TestUE20TheSentenceTakesItsNumberFromThePolicy proves the sentence changes with the policy's limit.
func TestUE20TheSentenceTakesItsNumberFromThePolicy(t *testing.T) {
	for _, limit := range []int64{1, 3, 12} {
		policy := contract.TrustPolicy{Limits: &contract.TrustPolicyLimits{MaxEnvironments: limit}}
		withEnvironments(13, limit)(&policy)
		sentence, ok := planlimit.SentenceOf(planlimit.Check(policy))
		if !ok || sentence != chain.PlanLimitSentence(limit) {
			t.Fatalf("got %q, want the sentence for %d", sentence, limit)
		}
	}
	if _, ok := planlimit.SentenceOf(errors.New("other")); ok {
		t.Fatal("got a sentence for an error that is not a plan limit")
	}
	if got := (planlimit.Error{Max: 2}).Error(); got != chain.CodePlanLimitEnvironments {
		t.Fatalf("got %q, want the code", got)
	}
}
