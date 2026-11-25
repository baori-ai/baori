package policy

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

type offer struct {
	name    string
	change  func(*contract.TrustPolicy)
	signers func(keyRing) []testKey
	now     string
	code    string
}

func runOffers(t *testing.T, base func(keyRing) contract.TrustPolicy, offers []offer) {
	t.Helper()
	c := newChain(t)
	ring := newRing(t)
	current := currentOf(t, base(ring))
	for _, one := range offers {
		t.Run(one.name, func(t *testing.T) {
			next := nextOf(t, current, one.change)
			now := one.now
			if now == "" {
				now = september
			}
			_, err := c.Accept(current, bundleOf(t, payloadOf(t, next), one.signers(ring)...), at(t, now))
			if one.code == "" && err != nil {
				t.Fatalf("got %v, want the policy accepted", err)
			}
			if one.code != "" {
				refusedWith(t, err, one.code)
			}
		})
	}
}

func signedBy(pick func(keyRing) []testKey) func(keyRing) []testKey { return pick }

func byA(r keyRing) []testKey       { return []testKey{r.a} }
func byAB(r keyRing) []testKey      { return []testKey{r.a, r.b} }
func byTest(r keyRing) []testKey    { return []testKey{r.test} }
func byOutside(r keyRing) []testKey { return []testKey{r.outside} }

func addGitHub(p *contract.TrustPolicy) {
	p.CIIdentities = []contract.TrustPolicyCIIdentitiesItem{gitHub(map[string]string{
		claimRepository: "123456", claimOwner: "654321",
		claimWorkflow: "acme/shop/.github/workflows/release.yml@refs/heads/main", claimRef: mainRef,
	})}
}

func gitHub(claims map[string]string) contract.TrustPolicyCIIdentitiesItem {
	raw := make(map[string]json.RawMessage, len(claims))
	for name, value := range claims {
		encoded, err := json.Marshal(value)
		if err == nil {
			raw[name] = encoded
		}
	}
	return contract.TrustPolicyCIIdentitiesItem{
		Provider: "github", Issuer: "https://token.actions.githubusercontent.com", Signing: "keyless", Claims: raw,
		Scope: []string{chain.ScopeTest}, Label: "release workflow", AddedAt: addedAt,
	}
}

// TestNamedChainRefusals offers Accept a policy signed by an outside key, a skipped sequence, a widening with one
// signature, a strict key without presence and a CI identity matched only by name, and each is refused by its code.
//
// @obligation AC-2
func TestNamedChainRefusals(t *testing.T) {
	runOffers(t, basePolicy, []offer{
		{name: "signed by an outside key", change: withPeople(), signers: byOutside, code: "policy-signer-outside"},
		{
			name: skippedSequence, change: func(p *contract.TrustPolicy) { p.Sequence += 2 },
			signers: byA, code: "policy-sequence-skipped",
		},
		{name: "a widening with one signature", change: addGitHub, signers: byA, code: "policy-widening-one-signature"},
		{
			name: "a strict key without presence", signers: byAB, code: "policy-strict-without-presence",
			change: func(p *contract.TrustPolicy) { p.Keys[2].Scope = []string{chain.ScopeTest, chain.ScopeStrict} },
		},
		{
			name: "a CI identity matched only by name", signers: byAB, code: "policy-ci-name-only",
			change: func(p *contract.TrustPolicy) {
				p.CIIdentities = []contract.TrustPolicyCIIdentitiesItem{gitHub(map[string]string{
					"repository": "acme/shop", claimRef: mainRef, "event_name": "push",
				})}
			},
		},
	})
}

// TestRemovalNeedsTwo removes the other person's strict key with one signature, refused, and the signer's own key
// with one signature, accepted, while two people hold strict keys.
//
// @obligation AC-6
func TestRemovalNeedsTwo(t *testing.T) {
	runOffers(t, basePolicy, []offer{
		{
			name: "the other person's strict key with one signature", signers: byA, code: "policy-remove-needs-two",
			change: func(p *contract.TrustPolicy) { p.Keys = p.Keys[:1:1] },
		},
		{
			name: "the other person's strict key signed by two people", signers: byAB,
			change: func(p *contract.TrustPolicy) { p.Keys = p.Keys[:1:1] },
		},
		{
			name: "the signer's own key with one signature", signers: signedBy(func(r keyRing) []testKey {
				return []testKey{r.b}
			}),
			change: func(p *contract.TrustPolicy) { p.Keys = []contract.TrustPolicyKeysItem{p.Keys[0], p.Keys[1]} },
		},
		{
			name: "the signer's own strict key with one signature", signers: byA,
			change: func(p *contract.TrustPolicy) { p.Keys = []contract.TrustPolicyKeysItem{p.Keys[1], p.Keys[2]} },
		},
	})
}

// TestRemovingAStrictKeyWithOneStrictPersonNeedsOne removes a solo owner's second strict key with the other.
func TestRemovingAStrictKeyWithOneStrictPersonNeedsOne(t *testing.T) {
	solo := func(r keyRing) contract.TrustPolicy {
		policy := basePolicy(r)
		second := newKey(t, "hardware-a", personA, true, chain.ScopeTest, chain.ScopeStrict)
		policy.Keys = entries(r.a, second, r.test)
		return policy
	}
	runOffers(t, solo, []offer{{
		name: "the owner's hardware key", signers: byA,
		change: func(p *contract.TrustPolicy) { p.Keys = []contract.TrustPolicyKeysItem{p.Keys[0], p.Keys[2]} },
	}})
}

// TestExpiryAndRemovedKey refuses a policy living 13 months and one signed by a key removed two policies earlier.
//
// @obligation AC-52
func TestExpiryAndRemovedKey(t *testing.T) {
	runOffers(t, basePolicy, []offer{{
		name: "thirteen months", signers: byA, code: "policy-expiry-too-long",
		change: func(p *contract.TrustPolicy) { p.ExpiresAt = "2027-10-01T09:00:00Z" },
	}})
	c := newChain(t)
	ring := newRing(t)
	first := basePolicy(ring)
	first.Keys = entries(ring.a, ring.b, ring.test, ring.outside)
	history := []contract.TrustPolicy{first}
	for range 2 {
		current := currentOf(t, history[len(history)-1])
		history = append(history, nextOf(t, current, func(p *contract.TrustPolicy) { p.Keys = entries(ring.a, ring.b) }))
	}
	signed := make([]chain.Signed, 0, len(history))
	for _, policy := range history {
		payload := payloadOf(t, policy)
		signed = append(signed, chain.Signed{Digest: chain.DigestOf(payload), Payload: payload})
	}
	current, ok, err := c.CurrentOf(signed)
	if err != nil || !ok || len(current.Removed) != 2 {
		t.Fatalf("got %v %v %v, want two removed keys", current.Removed, ok, err)
	}
	for _, signers := range [][]testKey{{ring.outside}, {ring.a, ring.outside}} {
		next := nextOf(t, current, withPeople())
		_, err := c.Accept(current, bundleOf(t, payloadOf(t, next), signers...), at(t, september))
		refusedWith(t, err, "policy-key-removed")
	}
	readded := nextOf(t, current, func(p *contract.TrustPolicy) { p.Keys = entries(ring.a, ring.b, ring.outside) })
	_, err = c.Accept(current, bundleOf(t, payloadOf(t, readded), ring.a, ring.b), at(t, september))
	refusedWith(t, err, "policy-key-removed")
}

// TestChainLinkRefusals refuses a wrong previous, short signatures and a bundle that is not a policy.
func TestChainLinkRefusals(t *testing.T) {
	twoRequired := func(r keyRing) contract.TrustPolicy {
		policy := basePolicy(r)
		policy.SignersRequired = 2
		return policy
	}
	runOffers(t, twoRequired, []offer{
		{
			name: "previous names another policy", signers: byAB, code: "policy-previous-mismatch",
			change: func(p *contract.TrustPolicy) { p.Previous = nil },
		},
		{name: "one of two signatures", change: withPeople(), signers: byA, code: "policy-signatures-short"},
		{name: "two signatures", change: withPeople(), signers: byAB},
		{name: "the test key adds a system", signers: byTest, code: "policy-test-key-change", change: addSystem},
	})
}

func addSystem(p *contract.TrustPolicy) {
	staging := p.Environments["staging"]
	staging.Reach.Systems = []contract.TrustPolicyEnvironmentsValueReachSystemsItem{{Host: "crm.example", Data: "test"}}
	p.Environments["staging"] = staging
}

// TestNotAPolicyIsRefused refuses signed bytes that are not a trust policy and a bundle that does not read.
func TestNotAPolicyIsRefused(t *testing.T) {
	c := newChain(t)
	ring := newRing(t)
	current := currentOf(t, basePolicy(ring))
	other := nextOf(t, current, func(p *contract.TrustPolicy) { p.DocType = "baori.release" })
	for name, bundle := range map[string][]byte{
		"not JSON":       bundleOf(t, []byte(`[1]`), ring.a),
		"another schema": bundleOf(t, payloadOf(t, other), ring.a),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := c.Accept(current, bundle, at(t, september)); !errors.Is(err, ErrNotPolicy) {
				t.Fatalf("got %v, want ErrNotPolicy", err)
			}
		})
	}
	if _, err := c.Accept(current, []byte(`{}`), at(t, september)); err == nil {
		t.Fatal("got a bundle that does not read accepted")
	}
}
