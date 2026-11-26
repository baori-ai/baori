package chain

import (
	"crypto/x509"
	"encoding/base64"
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
