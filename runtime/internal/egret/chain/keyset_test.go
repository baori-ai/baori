package chain

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
)

type policyKey struct {
	id     string
	key    *ecdsa.PrivateKey
	scopes []string
}

func newPolicyKey(t *testing.T, scopes ...string) policyKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(key.Public())
	if err != nil {
		t.Fatal(err)
	}
	return policyKey{id: DigestOf(der), key: key, scopes: scopes}
}

func (k policyKey) entry(t *testing.T) contract.TrustPolicyKeysItem {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(k.key.Public())
	if err != nil {
		t.Fatal(err)
	}
	return contract.TrustPolicyKeysItem{
		KeyID: contract.Digest(k.id), Algorithm: "ecdsa-p256-sha256", Scope: k.scopes,
		PublicKey: base64.StdEncoding.EncodeToString(der),
	}
}

func (k policyKey) sign(t *testing.T) []byte {
	t.Helper()
	signer, err := dsse.NewSigner(k.id, dsse.SchemeECDSAP256SHA256, k.key)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := signer.Sign(dsse.PayloadTypeC9DesiredState, []byte(`{"policy":true}`))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func verifies(t *testing.T, set *dsse.KeySet, envelope []byte) bool {
	t.Helper()
	_, err := dsse.NewVerifier(set).Verify(envelope, dsse.PayloadTypeC9DesiredState)
	return err == nil
}

// @obligation AC-36
// TestKeySetOfSkipsRemovedKeys proves the key set of a policy verifies a key it lists for the scope, and not a key the
// next policy removed, a key outside the scope, or a key whose algorithm, encoding or type does not read.
func TestKeySetOfSkipsRemovedKeys(t *testing.T) {
	kept := newPolicyKey(t, ScopeStrict, ScopeTest)
	removed := newPolicyKey(t, ScopeStrict)
	testOnly := newPolicyKey(t, ScopeTest)
	unknown, badBase64, badDER, wrongType := kept.entry(t), kept.entry(t), kept.entry(t), kept.entry(t)
	unknown.Algorithm = "ed25519"
	badBase64.PublicKey = "not base64!"
	der := []byte("not a key")
	badDER.KeyID, badDER.PublicKey = contract.Digest(DigestOf(der)), base64.StdEncoding.EncodeToString(der)
	wrongType.Algorithm = "rsa-2048-pss-sha256"
	current := contract.TrustPolicy{Keys: []contract.TrustPolicyKeysItem{
		kept.entry(t), removed.entry(t), testOnly.entry(t),
	}}
	for _, entry := range []contract.TrustPolicyKeysItem{unknown, badBase64, badDER, wrongType} {
		if _, ok := keyOf(entry, ScopeStrict); ok {
			t.Fatalf("got %s kept although its algorithm, encoding or type does not read, want it left out", entry.KeyID)
		}
	}
	next := contract.TrustPolicy{Keys: []contract.TrustPolicyKeysItem{kept.entry(t), testOnly.entry(t)}}
	cases := []struct {
		name   string
		policy contract.TrustPolicy
		scope  string
		key    policyKey
		want   bool
	}{
		{"a kept key", next, ScopeStrict, kept, true},
		{"a removed key before its removal", current, ScopeStrict, removed, true},
		{"a removed key", next, ScopeStrict, removed, false},
		{"a test key for strict", next, ScopeStrict, testOnly, false},
		{"a test key for test", next, ScopeTest, testOnly, true},
	}
	for _, c := range cases {
		set, err := KeySetOf(c.policy, c.scope)
		if err != nil {
			t.Fatalf("%s: got %v building the set, want it built", c.name, err)
		}
		if got := verifies(t, set, c.key.sign(t)); got != c.want {
			t.Fatalf("%s: got verified %v, want %v", c.name, got, c.want)
		}
	}
}

// TestKeySetOfLeavesOutAKeyIDBoundToOtherBytes proves a key whose key_id is not the digest of its own public key never
// verifies: another person's key id over a stolen public key, or one device listed under a second key id, signs
// nothing.
func TestKeySetOfLeavesOutAKeyIDBoundToOtherBytes(t *testing.T) {
	owner, thief := newPolicyKey(t, ScopeStrict), newPolicyKey(t, ScopeStrict)
	swapped := owner.entry(t)
	swapped.PublicKey = thief.entry(t).PublicKey
	set, err := KeySetOf(contract.TrustPolicy{Keys: []contract.TrustPolicyKeysItem{swapped}}, ScopeStrict)
	if err != nil {
		t.Fatal(err)
	}
	forged := policyKey{id: owner.id, key: thief.key}
	if verifies(t, set, forged.sign(t)) {
		t.Fatalf("got a signature verified under a key id bound to other bytes, want it left out")
	}
	if _, ok := BoundKey(swapped); ok {
		t.Fatalf("got a key id over another key's bytes bound, want it unbound")
	}
}

// TestKeySetOfRefusesADuplicateKeyID proves two keys with one key_id refuse the whole set, and an RSA key fits its
// algorithm.
func TestKeySetOfRefusesADuplicateKeyID(t *testing.T) {
	key := newPolicyKey(t, ScopeStrict)
	_, err := KeySetOf(contract.TrustPolicy{Keys: []contract.TrustPolicyKeysItem{key.entry(t), key.entry(t)}},
		ScopeStrict)
	var refusal *dsse.Refusal
	if !errors.As(err, &refusal) || refusal.Code != dsse.CodeUnsupportedKey {
		t.Fatalf("got %v, want unsupported-key", err)
	}
	private, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKIXPublicKey(&private.PublicKey)
	entry := contract.TrustPolicyKeysItem{
		KeyID: contract.Digest(DigestOf(der)), Algorithm: "rsa-2048-pss-sha256", Scope: []string{ScopeStrict},
		PublicKey: base64.StdEncoding.EncodeToString(der),
	}
	if _, ok := keyOf(entry, ScopeStrict); !ok {
		t.Fatalf("got an RSA PSS key left out, want it kept")
	}
}
