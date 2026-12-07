package policy

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

func keyOf(id, person string, presence bool, scope ...string) contract.TrustPolicyKeysItem {
	return contract.TrustPolicyKeysItem{KeyID: contract.Digest(id), Person: person, Presence: presence, Scope: scope}
}

// @obligation AC-25
// TestAC25PeopleAreTheDistinctHoldersOfAStrictPresenceKey proves that keys without presence, keys of test scope alone
// and a person's second strict key do not add to the count, and that ids differing by case are one person.
func TestAC25PeopleAreTheDistinctHoldersOfAStrictPresenceKey(t *testing.T) {
	trust := contract.TrustPolicy{
		Keys: []contract.TrustPolicyKeysItem{
			keyOf("sha256:a", "01J0000000000000000000000A", true, chain.ScopeStrict),
			keyOf("sha256:b", "01j0000000000000000000000a", true, chain.ScopeStrict, chain.ScopeTest),
			keyOf("sha256:c", "01J0000000000000000000000B", false, chain.ScopeStrict),
			keyOf("sha256:d", "01J0000000000000000000000C", true, chain.ScopeTest),
			keyOf("sha256:e", "01J0000000000000000000000D", false, chain.ScopeTest),
			keyOf("sha256:f", "01J0000000000000000000000E", true, chain.ScopeStrict),
		},
		Environments: map[string]contract.TrustPolicyEnvironmentsValue{"staging": {}, "production": {}},
	}
	if got := StrictPeopleOf(trust); got != 2 {
		t.Fatalf("got %d people, want 2: the first person (two keys) and the last", got)
	}
	raw, err := json.Marshal(trust)
	if err != nil {
		t.Fatal(err)
	}
	summary, err := SummaryWith(context.Background(), chain.Signed{Digest: chain.DigestOf(raw), Payload: raw}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Counts.People != 2 || summary.Counts.Keys != 6 || summary.Counts.Environments != 2 {
		t.Fatalf("got %+v, want 2 people of 6 keys in 2 environments", summary.Counts)
	}
}
