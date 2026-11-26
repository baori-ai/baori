package policy

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// withKeyB rewrites the other person's strict key B in place with one change.
func withKeyB(change func(*contract.TrustPolicyKeysItem)) func(*contract.TrustPolicy) {
	return func(p *contract.TrustPolicy) {
		p.Keys = slices.Clone(p.Keys)
		change(&p.Keys[1])
	}
}

// TestRewritingAnotherPersonsKeyInPlace proves a key entry rewritten in place is the old key removed and a new one
// added: another person's strict key given other bytes, moved to the signer's person or demoted to test is refused
// with one signature, and the same changes pass when both people sign.
func TestRewritingAnotherPersonsKeyInPlace(t *testing.T) {
	var thief testKey
	base := func(r keyRing) contract.TrustPolicy {
		thief = r.outside
		return basePolicy(r)
	}
	swapped := withKeyB(func(k *contract.TrustPolicyKeysItem) { k.PublicKey = thief.entry.PublicKey })
	moved := withKeyB(func(k *contract.TrustPolicyKeysItem) { k.Person = personA })
	demoted := withKeyB(func(k *contract.TrustPolicyKeysItem) { k.Scope = []string{chain.ScopeTest} })
	runOffers(t, base, []offer{
		{name: "other bytes under its key id", change: swapped, signers: byA, code: codePersonUnbound},
		{name: "moved to the signer", change: moved, signers: byA, code: codeWideningOne},
		{name: "demoted to test", change: demoted, signers: byA, code: codeRemoveNeedsTwo},
		{name: "moved with both people", change: moved, signers: byAB},
		{name: "demoted with both people", change: demoted, signers: byAB},
		{
			name: "only its label changed", signers: byA,
			change: withKeyB(func(k *contract.TrustPolicyKeysItem) { k.Label = "hardware-b, renamed" }),
		},
	})
}

// withKeyK is the base policy with the outside key as a test-scoped presence key of a person.
func withKeyK(person string) func(keyRing) contract.TrustPolicy {
	return func(r keyRing) contract.TrustPolicy {
		policy := basePolicy(r)
		k := r.outside.entry
		k.Scope, k.Person = []string{chain.ScopeTest}, contract.Ulid(person)
		policy.Keys = append(slices.Clone(policy.Keys), k)
		return policy
	}
}

// TestATestKeyNeverStandsInForTheSecondPerson proves only strict presence keys count as people for a removal: a
// test-scoped presence key of a made-up person, or one claiming the removed key's own person, is not the second
// person, so removing the other person's strict key stays refused.
func TestATestKeyNeverStandsInForTheSecondPerson(t *testing.T) {
	dropB := func(p *contract.TrustPolicy) {
		p.Keys = slices.DeleteFunc(slices.Clone(p.Keys), func(k contract.TrustPolicyKeysItem) bool {
			return k.Person == personB && slices.Contains(k.Scope, chain.ScopeStrict)
		})
	}
	byAK := signedBy(func(r keyRing) []testKey { return []testKey{r.a, r.outside} })
	for name, person := range map[string]string{"a made-up person": personN, "the removed key's person": personB} {
		t.Run(name, func(t *testing.T) {
			runOffers(t, withKeyK(person), []offer{
				{name: "signed by A and the test key", change: dropB, signers: byAK, code: codeRemoveNeedsTwo},
			})
		})
	}
}

// TestOneDeviceIsNeverTwoKeys proves a public key listed under a key id that is not its digest, or listed twice, is
// refused with policy-person-unbound, so one device never counts as two signers or two people.
func TestOneDeviceIsNeverTwoKeys(t *testing.T) {
	ring := newRing(t)
	twin := ring.a.entry
	twin.KeyID, twin.Person, twin.Scope = ring.outside.entry.KeyID, personN, []string{chain.ScopeTest}
	policy := basePolicy(ring)
	policy.Keys = append(slices.Clone(policy.Keys), twin)
	refusedWith(t, Check(policy), codePersonUnbound)
	twice := contract.TrustPolicy{Keys: entries(ring.a, ring.a)}
	refusedWith(t, checkBound(twice), codePersonUnbound)
	notBase64 := contract.TrustPolicy{Keys: []contract.TrustPolicyKeysItem{ring.a.entry}}
	notBase64.Keys[0].PublicKey = "not base64!"
	refusedWith(t, checkBound(notBase64), codePersonUnbound)
	if samePublic("not a key", ring.a.private.Public()) {
		t.Fatal("got a value that is no key equal to a key")
	}
}

// TestARemovedKeyNeverReturnsUnderAnotherID proves removal remembers the public key: a removed key listed again under
// another key id is policy-key-removed, and a stored key whose key id was not its digest is remembered by both.
func TestARemovedKeyNeverReturnsUnderAnotherID(t *testing.T) {
	c := newChain(t)
	ring := newRing(t)
	current := currentOf(t, basePolicy(ring), string(ring.outside.entry.KeyID))
	back := ring.outside.entry
	back.KeyID = contract.Digest("sha256:" + strings.Repeat("ab", 32))
	next := nextOf(t, current, func(p *contract.TrustPolicy) { p.Keys = append(slices.Clone(p.Keys), back) })
	_, err := c.Accept(current, bundleOf(t, payloadOf(t, next), ring.a, ring.b), at(t, september))
	refusedWith(t, err, codeKeyRemoved)
	before := contract.TrustPolicy{Keys: []contract.TrustPolicyKeysItem{back}}
	removed := removedFrom(before, contract.TrustPolicy{})
	if !slices.Equal(removed, []string{string(back.KeyID), string(ring.outside.entry.KeyID)}) {
		t.Fatalf("got %v removed, want the key id and the digest of its public key", removed)
	}
	back.PublicKey = "not base64!"
	if removed := removedFrom(contract.TrustPolicy{Keys: []contract.TrustPolicyKeysItem{back}},
		contract.TrustPolicy{}); len(removed) != 1 {
		t.Fatalf("got %v removed, want the key id alone for bytes that do not read", removed)
	}
}

// TestDatesAreHeldToTheServerClock proves created_at may run at most five minutes ahead of the server's clock and
// expires_at at most 12 months and five minutes after it, at their boundaries, so a policy dated years ahead never
// stretches its life, a renewal included.
func TestDatesAreHeldToTheServerClock(t *testing.T) {
	dated := func(created, expires string) func(*contract.TrustPolicy) {
		return func(p *contract.TrustPolicy) {
			withPeople()(p)
			p.CreatedAt, p.ExpiresAt = contract.UtcTime(created), contract.UtcTime(expires)
		}
	}
	runOffers(t, basePolicy, []offer{
		{name: "created at the skew", change: dated("2026-09-01T10:05:00Z", "2027-09-01T10:05:00Z"), signers: byA},
		{
			name: "created a second past the skew", signers: byA, code: codeExpiryTooLong,
			change: dated("2026-09-01T10:05:01Z", "2027-09-01T09:00:00Z"),
		},
		{
			name: "a renewal dated years ahead", signers: byA, now: "2027-05-02T10:00:00Z", code: codeExpiryTooLong,
			change: func(p *contract.TrustPolicy) {
				p.CreatedAt, p.ExpiresAt = "2036-01-01T09:00:00Z", "2036-12-31T09:00:00Z"
			},
		},
	})
	now := at(t, september)
	refusedWith(t, checkClock(contract.TrustPolicy{
		CreatedAt: september, ExpiresAt: "2027-09-01T10:05:01Z",
	}, now), codeExpiryTooLong)
	for _, unreadable := range []contract.TrustPolicy{
		{CreatedAt: notATime, ExpiresAt: september}, {CreatedAt: september, ExpiresAt: notATime},
	} {
		if err := checkClock(unreadable, now); !errors.Is(err, ErrNotPolicy) {
			t.Fatalf("got %v, want ErrNotPolicy for a date that does not read", err)
		}
	}
}

// TestPersonIDsCompareWithoutCase proves person ids that differ only by case are one person: a solo owner removes
// their own second strict key with one signature, and observed state counts one person.
func TestPersonIDsCompareWithoutCase(t *testing.T) {
	ring := newRing(t)
	second := ring.outside.entry
	second.Person = contract.Ulid(strings.ToLower(personA))
	policy := basePolicy(ring)
	policy.Keys = []contract.TrustPolicyKeysItem{ring.a.entry, second}
	current := currentOf(t, policy)
	next := nextOf(t, current, func(p *contract.TrustPolicy) { p.Keys = entries(ring.a) })
	if err := authorise(current, next, []string{string(ring.a.entry.KeyID)}, at(t, september)); err != nil {
		t.Fatalf("got %v, want the owner's own key removed with one signature", err)
	}
	summary, err := SummaryOf(current.Signed)
	if err != nil || summary.Counts.People != 1 {
		t.Fatalf("got %+v %v, want one person", summary, err)
	}
	if !SamePerson(personA, strings.ToLower(personA)) || SamePerson(personA, personB) {
		t.Fatal("got person ids compared by case")
	}
}
