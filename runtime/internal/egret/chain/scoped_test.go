package chain

import (
	"bytes"
	"encoding/base64"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
)

// The codes and environments the scoped verify tests use.
const (
	refusedUnsigned   = "x-unsigned"
	refusedNotAllowed = "x-not-allowed"
	previewEnv        = "preview"
	stagingEnv        = "staging"
)

// bundleFor wraps a key's signed envelope in a Sigstore bundle.
func bundleFor(t *testing.T, k policyKey) []byte {
	t.Helper()
	return []byte(`{"mediaType":"` + dsse.BundleMediaType + `","dsseEnvelope":` + string(k.sign(t)) + `}`)
}

// policyOf is a policy holding these keys, presence ones marked, and one test and one strict environment.
func policyOf(t *testing.T, presence bool, keys ...policyKey) contract.TrustPolicy {
	t.Helper()
	policy := contract.TrustPolicy{Environments: map[string]contract.TrustPolicyEnvironmentsValue{
		previewEnv: {Rules: ScopeTest}, stagingEnv: {Rules: ScopeStrict},
	}}
	for _, k := range keys {
		entry := k.entry(t)
		entry.Presence = presence
		policy.Keys = append(policy.Keys, entry)
	}
	return policy
}

// TestScopesForGivesEachEnvironmentItsScopes proves production and a strict environment take strict alone, a test
// environment takes both, and an unnamed one none.
func TestScopesForGivesEachEnvironmentItsScopes(t *testing.T) {
	policy := policyOf(t, false)
	cases := map[string]int{production: 1, stagingEnv: 1, previewEnv: 2, "unnamed": 0}
	for environment, want := range cases {
		if got := ScopesFor(policy, environment); len(got) != want {
			t.Fatalf("%s: got %v, want %d scopes", environment, got, want)
		}
	}
}

// TestUnsignedBundleTellsANoSignatureBundleApart proves a bundle with an empty signature list is unsigned, and a signed
// one or text that is not a bundle is not.
func TestUnsignedBundleTellsANoSignatureBundleApart(t *testing.T) {
	if !UnsignedBundle([]byte(`{"dsseEnvelope":{"signatures":[]}}`)) {
		t.Fatal("want a bundle with no signature to be unsigned")
	}
	if UnsignedBundle(bundleFor(t, newPolicyKey(t, ScopeTest))) || UnsignedBundle([]byte("nope")) {
		t.Fatal("want a signed bundle and plain text not to be unsigned")
	}
}

// TestVerifyScopedTakesOnlyTheKeysAllowedOnTheEnvironment proves a test key verifies on a test environment and not on
// a strict one, production takes a presence key alone, and a changed, foreign or unreadable bundle is refused with its
// code.
func TestVerifyScopedTakesOnlyTheKeysAllowedOnTheEnvironment(t *testing.T) {
	test := newPolicyKey(t, ScopeTest)
	strict := newPolicyKey(t, ScopeStrict)
	policy := policyOf(t, false, test, strict)
	steps := []struct {
		name, environment, payloadType, want string
		bundle                               []byte
		policy                               contract.TrustPolicy
	}{
		{"test key on a test environment", previewEnv, "", "", bundleFor(t, test), policy},
		{"test key on a strict environment", stagingEnv, "", refusedNotAllowed, bundleFor(t, test), policy},
		{"strict key without presence on production", production, "", refusedNotAllowed, bundleFor(t, strict), policy},
		{"strict presence key on production", production, "", "", bundleFor(t, strict), policyOf(t, true, strict)},
		{"text that is not a bundle", previewEnv, "", CodeBadBundle, []byte("nope"), policy},
		{"changed bytes", previewEnv, "", refusedUnsigned, changed(bundleFor(t, test)), policy},
		{"another payload type", previewEnv, "other", CodeBadBundle, bundleFor(t, test), policy},
		{"duplicate key ids", previewEnv, "", refusedNotAllowed, bundleFor(t, test), policyOf(t, false, test, test)},
	}
	for _, step := range steps {
		payloadType := step.payloadType
		if payloadType == "" {
			payloadType = string(dsse.PayloadTypeC9DesiredState)
		}
		_, _, got := VerifyScoped(step.bundle, step.policy, step.environment, payloadType, ScopedRefusals{
			Unsigned: refusedUnsigned, NotAllowed: refusedNotAllowed,
		})
		if got != step.want {
			t.Fatalf("%s: got %q, want %q", step.name, got, step.want)
		}
	}
}

// changed flips the signed payload so its signature no longer holds.
func changed(bundle []byte) []byte {
	signed := base64.StdEncoding.EncodeToString([]byte(`{"policy":true}`))
	other := base64.StdEncoding.EncodeToString([]byte(`{"policy":false}`))
	return bytes.Replace(bundle, []byte(signed), []byte(other), 1)
}
