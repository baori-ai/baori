package observe

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/policy"
)

func policyRaw(t *testing.T, trust contract.TrustPolicy) *egret.PolicySummary {
	t.Helper()
	raw, err := json.Marshal(trust)
	if err != nil {
		t.Fatal(err)
	}
	summary, err := policy.SummaryOf(chain.Signed{Digest: chain.DigestOf(raw), Payload: raw})
	if err != nil {
		t.Fatal(err)
	}
	return summary
}

func observedOf(trust contract.TrustPolicy, summary *egret.PolicySummary) egret.ObservedState {
	observer := &Observer{
		Guard: fixedGuard{}, Refusals: NewRefusals(clock{}, &bytes.Buffer{}, nil),
		Policy: func(context.Context) *egret.PolicySummary { return summary },
		Road:   Road{Policy: func(context.Context) (contract.TrustPolicy, bool) { return trust, true }},
	}
	return observer.Observe(context.Background(), egret.ObservedState{Health: egret.HealthOK}, time.Time{})
}

func threeEnvironments(limits *contract.TrustPolicyLimits) contract.TrustPolicy {
	return contract.TrustPolicy{
		Sequence: 1, Limits: limits,
		Environments: map[string]contract.TrustPolicyEnvironmentsValue{"dev": {}, "staging": {}, "production": {}},
	}
}

// @obligation AC-23
// TestAC23NoLimitsGivesNoLimitsBlockAndTheEnvironmentCountIsStillReported proves a policy with no limits gives
// observed state no limits block, which is the drift flag, while counts.environments still says how many environments
// the policy names.
func TestAC23NoLimitsGivesNoLimitsBlockAndTheEnvironmentCountIsStillReported(t *testing.T) {
	trust := threeEnvironments(nil)
	state := observedOf(trust, policyRaw(t, trust))
	if state.TrustPolicy == nil || state.TrustPolicy.Counts.Environments != 3 || state.Valid() != nil {
		t.Fatalf("counts %+v, valid %v", state.TrustPolicy, state.Valid())
	}
	if state.Limits != nil {
		t.Fatalf("no limits gave a limits block %+v", state.Limits)
	}
}

// @obligation AC-23
// TestAC23WithLimitsTheLimitsBlockAndTheEnvironmentCountAgree proves that with limits the block and counts.environments
// both say how many environments the policy names.
func TestAC23WithLimitsTheLimitsBlockAndTheEnvironmentCountAgree(t *testing.T) {
	trust := threeEnvironments(&contract.TrustPolicyLimits{MaxEnvironments: 2})
	state := observedOf(trust, policyRaw(t, trust))
	if state.TrustPolicy == nil || state.TrustPolicy.Counts.Environments != 3 || state.Valid() != nil {
		t.Fatalf("counts %+v, valid %v", state.TrustPolicy, state.Valid())
	}
	if state.Limits == nil || state.Limits.Environments != 3 || state.Limits.MaxEnvironments != 2 {
		t.Fatalf("limits gave %+v, want 3 of 2", state.Limits)
	}
}
