package policyapi

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

func countsOfPolicy(t *testing.T, trust contract.TrustPolicy) (people, environments int) {
	t.Helper()
	raw, err := json.Marshal(trust)
	if err != nil {
		t.Fatal(err)
	}
	summary, err := summaryOf(context.Background(), chain.Signed{Digest: chain.DigestOf(raw), Payload: raw}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return summary.Counts.People, summary.Counts.Environments
}

// @obligation AC-25
// TestAC25TheSummaryCountsDistinctStrictPresenceKeyHolders proves the summary's people count is the distinct persons
// holding a strict presence key: a person with two strict keys counts once, and keys with no presence or of test scope
// alone count none.
func TestAC25TheSummaryCountsDistinctStrictPresenceKeyHolders(t *testing.T) {
	key := func(person string, presence bool, scope ...string) contract.TrustPolicyKeysItem {
		return contract.TrustPolicyKeysItem{Person: person, Presence: presence, Scope: scope}
	}
	trust := contract.TrustPolicy{Keys: []contract.TrustPolicyKeysItem{
		key("01J0000000000000000000000A", true, chain.ScopeStrict),
		key("01J0000000000000000000000A", true, chain.ScopeStrict),
		key("01J0000000000000000000000B", false, chain.ScopeStrict),
		key("01J0000000000000000000000C", true, chain.ScopeTest),
		key("01J0000000000000000000000D", true, chain.ScopeStrict, chain.ScopeTest),
	}}
	if people, _ := countsOfPolicy(t, trust); people != 2 {
		t.Fatalf("got %d people, want 2", people)
	}
}

// @obligation AC-23
// TestAC23TheSummaryCountsEnvironmentsWhateverTheLimits proves a policy with no limits still reports how many
// environments it names, so a drift against the plan limit shows.
func TestAC23TheSummaryCountsEnvironmentsWhateverTheLimits(t *testing.T) {
	trust := contract.TrustPolicy{Environments: map[string]contract.TrustPolicyEnvironmentsValue{
		"dev": {}, "staging": {}, "production": {},
	}}
	if _, environments := countsOfPolicy(t, trust); trust.Limits != nil || environments != 3 {
		t.Fatalf("got %d environments with limits %v, want 3 with none", environments, trust.Limits)
	}
}
