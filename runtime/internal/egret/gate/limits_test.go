package gate

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/policy/planlimit"
)

func planOf(limit int64, names ...string) contract.TrustPolicy {
	environments := map[string]contract.TrustPolicyEnvironmentsValue{}
	for _, name := range names {
		environments[name] = contract.TrustPolicyEnvironmentsValue{}
	}
	plan := contract.TrustPolicy{Environments: environments}
	if limit > 0 {
		plan.Limits = &contract.TrustPolicyLimits{MaxEnvironments: limit}
	}
	return plan
}

// @obligation UE-20
// @obligation AC-28
// TestUE20CheckLimitsRefusesBeyondMaxEnvironments proves a policy over max_environments, and a desired state naming an
// environment beyond the limit, are refused with plan-limit-environments and the policy's own number; exactly the
// maximum is accepted and no limits is unlimited.
func TestUE20CheckLimitsRefusesBeyondMaxEnvironments(t *testing.T) {
	cases := []struct {
		name        string
		plan        contract.TrustPolicy
		environment string
		refused     bool
	}{
		{"no limits", planOf(0, "a", "b", "c", "d", "e"), "f", false},
		{"under the maximum", planOf(3, "a", "b"), "a", false},
		{"exactly the maximum", planOf(3, "a", "b", "c"), "c", false},
		{"a new environment reaching the maximum", planOf(3, "a", "b"), "c", false},
		{"a fourth environment under three", planOf(3, "a", "b", "c", "d"), "a", true},
		{"a new environment beyond the maximum", planOf(3, "a", "b", "c"), "d", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := CheckLimits(c.plan, c.environment)
			if (err != nil) != c.refused {
				t.Fatalf("got %v, want refused %v", err, c.refused)
			}
			if !c.refused {
				return
			}
			if code := codeOf(err); code != chain.CodePlanLimitEnvironments {
				t.Fatalf("got code %q, want plan-limit-environments", code)
			}
			if sentence, ok := planlimit.SentenceOf(err); !ok || sentence != chain.PlanLimitSentence(3) {
				t.Fatalf("got %q, want the sentence with the policy's number", sentence)
			}
		})
	}
}

// @obligation UE-20
// TestUE20TheGateRefusesProductionOverThePlan proves production admission stops at the plan limit before the approval
// check and that exactly the maximum runs.
func TestUE20TheGateRefusesProductionOverThePlan(t *testing.T) {
	for name, c := range map[string]struct {
		limit int64
		want  string
	}{"two named and production over one": {1, chain.CodePlanLimitEnvironments}, "within three": {3, admitted}} {
		w := newWorld(t, Production, func(p *contract.TrustPolicy) {
			p.Limits = &contract.TrustPolicyLimits{MaxEnvironments: c.limit}
		})
		one := w.release(rel{sequence: 1})
		wantCode(t, name, w.promote(one, statement{sequence: 5, releases: []string{digestOf(one)}}), c.want)
	}
}
