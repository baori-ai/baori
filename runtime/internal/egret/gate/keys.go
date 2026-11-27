package gate

import (
	"crypto/ecdsa"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/dsse/keyless"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/policy"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// The ways a CI identity of the trust policy signs: keyless through Sigstore, or with a key it holds.
const (
	signingKey     = "key"
	signingKeyless = "keyless"
)

// Keyless verifies a keyless Sigstore bundle for one pinned CI identity; keyless.Verifier is the production one.
type Keyless interface {
	Verify(raw []byte, want dsse.PayloadType) ([]byte, error)
}

// KeylessUnder is the verifier factory the connector binds: keyless.Verifier against the trusted root in force, on
// the connector's own clock.
func KeylessUnder(root *keyless.TrustedRoot, clock func() time.Time) func(keyless.Identity) Keyless {
	return func(id keyless.Identity) Keyless {
		return keyless.NewVerifier(root, id, clock)
	}
}

// verified is who signed a release: the policy keys whose signature verified, the CI identities that sign with a key
// whose signature verified, and whether a keyless CI identity signed it.
type verified struct {
	keys    []string
	ciKeys  []string
	keyless bool
}

func (v verified) none() bool {
	return len(v.keys) == 0 && len(v.ciKeys) == 0 && !v.keyless
}

func (v verified) ci() bool {
	return len(v.ciKeys) > 0 || v.keyless
}

// signedUnder lists the distinct key ids of a set whose signature verified. A bundle no key of the set signed gives
// none; any other dsse refusal, such as changed bytes, refuses with its own code.
func signedUnder(bundle []byte, set *dsse.KeySet, payloadType dsse.PayloadType) ([]string, error) {
	_, ids, err := dsse.VerifyBundle(bundle, set, string(payloadType))
	var refusal *dsse.Refusal
	switch {
	case err == nil:
		return ids, nil
	case errors.As(err, &refusal) && refusal.Code == dsse.CodeWrongKey:
		return nil, nil
	case errors.As(err, &refusal):
		return nil, egret.Refusal{Code: string(refusal.Code)}
	default:
		return nil, err
	}
}

// keysOf lists the key ids of the named policy's scopes that signed a bundle and that the current policy still lists
// in the same scope, so a key a later policy removed or demoted never counts.
func keysOf(bundle []byte, pols policies, scopes []string) ([]string, error) {
	var out []string
	for _, scope := range scopes {
		set, err := chain.KeySetOf(pols.named, scope)
		if err != nil {
			return nil, chain.Refuse(CodeOutsidePolicy)
		}
		ids, err := signedUnder(bundle, set, dsse.PayloadTypeRelease)
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			if !slices.Contains(out, id) && inScope(pols.current, id, scope) {
				out = append(out, id)
			}
		}
	}
	return out, nil
}

// inScope reports whether the current policy lists a key in a scope and no policy removed it.
func inScope(current policy.Current, keyID, scope string) bool {
	return !slices.Contains(current.Removed, keyID) &&
		slices.ContainsFunc(current.Policy.Keys, func(key contract.TrustPolicyKeysItem) bool {
			return string(key.KeyID) == keyID && slices.Contains(key.Scope, scope)
		})
}

// ciTrusted reports whether a CI identity of the named policy signs for test environments, its one scope, and the
// current policy still lists the same identity there, so a CI identity a later policy removed never counts.
func ciTrusted(identity contract.TrustPolicyCIIdentitiesItem, current contract.TrustPolicy) bool {
	if !slices.Contains(identity.Scope, chain.ScopeTest) {
		return false
	}
	want := ciPin(identity)
	return slices.ContainsFunc(current.CIIdentities, func(one contract.TrustPolicyCIIdentitiesItem) bool {
		return slices.Contains(one.Scope, chain.ScopeTest) && ciPin(one) == want
	})
}

// ciPin is what makes a CI identity the same one across policies: everything but its label and when it was added.
func ciPin(identity contract.TrustPolicyCIIdentitiesItem) string {
	pinned := identity
	pinned.Label, pinned.AddedAt, pinned.Scope = "", "", nil
	raw, err := json.Marshal(pinned)
	if err != nil {
		return ""
	}
	return string(raw)
}

// ciKeySet is the key set of the CI identities that sign with a key and that ciTrusted keeps. The identity names no
// algorithm, so the scheme follows the key: ECDSA P-256, or RSA of at least 2048 bits with PKCS#1 v1.5, the one RSA
// scheme of the signer contract. An identity whose key_id is not the digest of its public key is left out.
func ciKeySet(pols policies) (*dsse.KeySet, error) {
	var keys []dsse.Key
	for _, identity := range pols.named.CIIdentities {
		if key, ok := ciKey(identity); ok && ciTrusted(identity, pols.current.Policy) {
			keys = append(keys, key)
		}
	}
	return dsse.NewKeySet(keys...)
}

func ciKey(identity contract.TrustPolicyCIIdentitiesItem) (dsse.Key, bool) {
	if identity.Signing != signingKey || identity.KeyID == nil || identity.PublicKey == nil {
		return dsse.Key{}, false
	}
	der, err := base64.StdEncoding.DecodeString(*identity.PublicKey)
	if err != nil || chain.DigestOf(der) != string(*identity.KeyID) {
		return dsse.Key{}, false
	}
	public, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return dsse.Key{}, false
	}
	scheme := dsse.SchemeECDSAP256SHA256
	if _, isRSA := public.(*rsa.PublicKey); isRSA {
		scheme = dsse.SchemeRSAPKCS1v15SHA256
	} else if _, isECDSA := public.(*ecdsa.PublicKey); !isECDSA {
		return dsse.Key{}, false
	}
	if !dsse.Fits(public, scheme) {
		return dsse.Key{}, false
	}
	return dsse.Key{ID: string(*identity.KeyID), Scheme: scheme, Public: public}, true
}

// identityOf is the keyless pin of a CI identity, matched on the stable ids its git host gives out once: for GitHub
// the repository and owner ids as Fulcio claims 1.15 and 1.17 and the workflow as the subject; for GitLab the project
// and namespace ids and the CI config as the subject. Another provider has no keyless pin and signs with a key.
func identityOf(identity contract.TrustPolicyCIIdentitiesItem) (keyless.Identity, bool) {
	pins := map[string][3]string{
		"github": {"repository_id", "repository_owner_id", "job_workflow_ref"},
		"gitlab": {"project_id", "namespace_id", "ci_config_ref_uri"},
	}
	names, ok := pins[identity.Provider]
	if !ok || identity.Signing != signingKeyless {
		return keyless.Identity{}, false
	}
	values := make([]string, 0, len(names))
	for _, name := range names {
		var value string
		if json.Unmarshal(identity.Claims[name], &value) != nil || value == "" {
			return keyless.Identity{}, false
		}
		values = append(values, value)
	}
	subject := "https://" + values[2]
	if identity.Provider == "github" {
		subject = "https://github.com/" + values[2]
	}
	return keyless.Identity{Issuer: identity.Issuer, SubjectURI: subject, Claims: map[string]string{
		keyless.SourceRepositoryIdentifier: values[0], keyless.SourceRepositoryOwnerIdentifier: values[1],
	}}, true
}

// personOf is the pseudonymous person a key id of the policies belongs to, or "" for a CI identity or an unknown key.
func personOf(keyID string, policies ...contract.TrustPolicy) string {
	for _, policy := range policies {
		for _, key := range policy.Keys {
			if string(key.KeyID) == keyID {
				return string(key.Person)
			}
		}
	}
	return ""
}

// kindOf is KindOf: the signer kind of the keys that signed a release. A CI identity is CI. Otherwise a key of the
// policy with presence is a person, and a key without presence, the silent test key, is the test key. Keys the policy
// does not list give no kind.
func kindOf(current contract.TrustPolicy, keyIDs []string, ci bool) seams.SignerKind {
	if ci {
		return seams.SignerCI
	}
	kind := seams.SignerKind("")
	for _, key := range current.Keys {
		if !slices.Contains(keyIDs, string(key.KeyID)) {
			continue
		}
		if key.Presence {
			return seams.SignerPerson
		}
		kind = seams.SignerTestKey
	}
	return kind
}

// KeylessIdentityOf is the keyless pin of a CI identity, as the road checks a keyless desired state against it; false
// for an identity that signs with a key or names no stable ids.
func KeylessIdentityOf(identity contract.TrustPolicyCIIdentitiesItem) (keyless.Identity, bool) {
	return identityOf(identity)
}
