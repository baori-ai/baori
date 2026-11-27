package chain

import (
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
)

// The key scopes of a trust policy: test signs for any test environment, strict for production and any strict one.
const (
	ScopeTest   = "test"
	ScopeStrict = "strict"
)

// KeySetOf is the dsse key set of the keys a trust policy lists for a scope, by their key_id. A key the policy no
// longer lists, one outside the scope, one whose algorithm this build does not know, one whose public key does not
// read or fit its algorithm and one whose key_id is not the digest of its public key are left out, so none of them
// verifies a signature. CI identities are not in it: a keyless
// one verifies through dsse/keyless. Two keys with one key_id refuse the whole set with unsupported-key.
func KeySetOf(policy contract.TrustPolicy, scope string) (*dsse.KeySet, error) {
	keys := make([]dsse.Key, 0, len(policy.Keys))
	for _, entry := range policy.Keys {
		if key, ok := keyOf(entry, scope); ok {
			keys = append(keys, key)
		}
	}
	return dsse.NewKeySet(keys...)
}

func keyOf(entry contract.TrustPolicyKeysItem, scope string) (dsse.Key, bool) {
	scheme, known := dsse.SchemeOfAlgorithm(entry.Algorithm)
	if !known || !slices.Contains(entry.Scope, scope) {
		return dsse.Key{}, false
	}
	der, ok := BoundKey(entry)
	if !ok {
		return dsse.Key{}, false
	}
	public, err := x509.ParsePKIXPublicKey(der)
	if err != nil || !dsse.Fits(public, scheme) {
		return dsse.Key{}, false
	}
	return dsse.Key{ID: string(entry.KeyID), Scheme: scheme, Public: public}, true
}

// BoundKey is the DER bytes of a key entry's public key when its key_id is their digest, as the trust policy defines
// it, and false for a public key that does not read or a key_id bound to other bytes.
func BoundKey(entry contract.TrustPolicyKeysItem) ([]byte, bool) {
	der, err := base64.StdEncoding.Strict().DecodeString(entry.PublicKey)
	if err != nil || DigestOf(der) != string(entry.KeyID) {
		return nil, false
	}
	return der, true
}

// production is the one environment the trust policy holds outside its environments map.
const production = "production"

// ScopedRefusals are the codes a scoped verify gives: Unsigned for a signature that names an allowed key and does not
// hold, NotAllowed when no allowed key signed.
type ScopedRefusals struct {
	Unsigned   string
	NotAllowed string
}

// UnsignedBundle reports whether a bundle carries no signature at all, so it is told apart from a malformed one.
func UnsignedBundle(raw []byte) bool {
	var bundle struct {
		DSSEEnvelope *struct {
			Signatures []json.RawMessage `json:"signatures"`
		} `json:"dsseEnvelope"`
	}
	return json.Unmarshal(raw, &bundle) == nil && bundle.DSSEEnvelope != nil && len(bundle.DSSEEnvelope.Signatures) == 0
}

// ScopesFor are the key scopes that may release to an environment: strict always, test only on an environment the
// policy marks test. Production is never in the environments map (the schema forbids it), so it takes the strict
// scope alone. Any other environment the policy does not name has none.
func ScopesFor(policy contract.TrustPolicy, environment string) []string {
	if environment == production {
		return []string{ScopeStrict}
	}
	rules, named := policy.Environments[environment]
	switch {
	case !named:
		return nil
	case rules.Rules == ScopeTest:
		return []string{ScopeStrict, ScopeTest}
	}
	return []string{ScopeStrict}
}

// VerifyScoped checks a bundle of this payload type under the keys allowed to release to the environment, presence
// keys alone on production. It gives the payload and the key ids that signed it, or a refusal code.
func VerifyScoped(
	bundle []byte, policy contract.TrustPolicy, environment, payloadType string, codes ScopedRefusals,
) ([]byte, []string, string) {
	if environment == production {
		policy.Keys = presenceKeys(policy.Keys)
	}
	for _, scope := range ScopesFor(policy, environment) {
		keys, err := KeySetOf(policy, scope)
		if err != nil {
			return nil, nil, codes.NotAllowed
		}
		payload, keyIDs, err := dsse.VerifyBundle(bundle, keys, payloadType)
		var refusal *dsse.Refusal
		switch {
		case err == nil:
			return payload, keyIDs, ""
		case !errors.As(err, &refusal):
			return nil, nil, CodeBadBundle
		case refusal.Code == dsse.CodeChangedBytes:
			return nil, nil, codes.Unsigned
		case refusal.Code != dsse.CodeWrongKey:
			return nil, nil, CodeBadBundle
		}
	}
	return nil, nil, codes.NotAllowed
}

// presenceKeys are the keys that need a person present to sign, the only ones that may act on production.
func presenceKeys(keys []contract.TrustPolicyKeysItem) []contract.TrustPolicyKeysItem {
	held := make([]contract.TrustPolicyKeysItem, 0, len(keys))
	for _, k := range keys {
		if k.Presence {
			held = append(held, k)
		}
	}
	return held
}
