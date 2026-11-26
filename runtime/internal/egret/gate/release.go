package gate

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/policy"
)

// releaseDoc is the release a desired state names: its exact bundle and payload, the parsed document, its raw
// projection and the key id of the envelope's first signature, the staging signer.
type releaseDoc struct {
	bundle     []byte
	payload    []byte
	doc        contract.Release
	projection json.RawMessage
	first      string
}

// policies are the policy in force and the policy the release names, which is the same or one accepted earlier.
type policies struct {
	current policy.Current
	named   contract.TrustPolicy
}

// readRelease reads the release bundle of the sync reply: the sha256 of its exact bytes must equal the desired
// state's bundle reference and the digest of its payload the desired release digest (release-digest-mismatch). It
// verifies nothing yet.
func readRelease(desired egret.DesiredState, bundle []byte) (releaseDoc, error) {
	if len(bundle) == 0 || chain.DigestOf(bundle) != desired.SigstoreBundleRef.Digest {
		return releaseDoc{}, chain.Refuse(CodeDigestMismatch)
	}
	envelope, err := dsse.EnvelopeOfBundle(bundle)
	if err != nil {
		return releaseDoc{}, chain.Refuse(CodeDigestMismatch)
	}
	payload, err := base64.StdEncoding.DecodeString(envelope.Payload)
	if err != nil || chain.DigestOf(payload) != desired.ReleaseDigest {
		return releaseDoc{}, chain.Refuse(CodeDigestMismatch)
	}
	var doc contract.Release
	var raw struct {
		Projection json.RawMessage `json:"projection"`
	}
	if json.Unmarshal(payload, &doc) != nil || json.Unmarshal(payload, &raw) != nil {
		return releaseDoc{}, chain.Refuse(CodeOutsidePolicy)
	}
	return releaseDoc{
		bundle: bundle, payload: payload, doc: doc, projection: raw.Projection, first: envelope.Signatures[0].KeyID,
	}, nil
}

// policiesOf reads the policy in force and the policy the release names: the current one, or one this server
// accepted earlier. A release naming no policy is checked against the current one. A policy this server has not
// received refuses with release-policy-unknown, which a later baori policy:send lifts.
func (g *Gate) policiesOf(doc contract.Release) (policies, error) {
	history, err := g.opts.Policies.History()
	if err != nil {
		return policies{}, fmt.Errorf("reading the policy history: %w", err)
	}
	current, ok, err := g.chain.CurrentOf(history)
	if err != nil {
		return policies{}, err
	}
	if !ok {
		return policies{}, chain.Refuse(CodePolicyUnknown)
	}
	if doc.TrustPolicy == nil || string(*doc.TrustPolicy) == current.Signed.Digest {
		return policies{current: current, named: current.Policy}, nil
	}
	signed, ok, err := g.opts.Policies.Accepted(string(*doc.TrustPolicy))
	if err != nil {
		return policies{}, fmt.Errorf("reading the policy the release names: %w", err)
	}
	if !ok {
		return policies{}, chain.Refuse(CodePolicyUnknown)
	}
	named, err := g.chain.Parse(signed.Payload)
	if err != nil {
		return policies{}, fmt.Errorf("reading the policy the release names: %w", err)
	}
	return policies{current: current, named: named}, nil
}

// signers verifies the release under the policy it names for the rules of an environment. A strict environment takes
// strict keys alone; a release only a test key or a CI identity signed is release-test-key-scope there. A test
// environment takes test and strict keys and the CI identities. No signer at all is release-outside-policy. A key a
// later policy removed never counts.
func (g *Gate) signers(rel releaseDoc, pols policies, rules string) (verified, error) {
	if rules == rulesStrict {
		return g.strictSigners(rel, pols)
	}
	signed, err := g.anySigner(rel, pols)
	if err != nil {
		return verified{}, err
	}
	if signed.none() {
		return verified{}, chain.Refuse(CodeOutsidePolicy)
	}
	return signed, nil
}

// strictSigners verifies the release under the strict keys of the named policy. A release that only a test key or a CI
// identity signed is release-test-key-scope.
func (g *Gate) strictSigners(rel releaseDoc, pols policies) (verified, error) {
	keys, err := keysOf(rel.bundle, pols.named, []string{chain.ScopeStrict}, pols.current.Removed)
	if err != nil || len(keys) > 0 {
		return verified{keys: keys}, err
	}
	test, err := g.anySigner(rel, pols)
	if err != nil {
		return verified{}, err
	}
	if !test.none() {
		return verified{}, chain.Refuse(CodeTestKeyScope)
	}
	return verified{}, chain.Refuse(CodeOutsidePolicy)
}

// anySigner verifies the release under every key and CI identity the named policy lists for test environments.
func (g *Gate) anySigner(rel releaseDoc, pols policies) (verified, error) {
	keys, err := keysOf(rel.bundle, pols.named, []string{chain.ScopeStrict, chain.ScopeTest}, pols.current.Removed)
	if err != nil {
		return verified{}, err
	}
	set, err := ciKeySet(pols.named)
	if err != nil {
		return verified{}, chain.Refuse(CodeOutsidePolicy)
	}
	ciKeys, err := signedUnder(rel.bundle, set, dsse.PayloadTypeRelease)
	if err != nil {
		return verified{}, err
	}
	signed := verified{keys: keys, ciKeys: ciKeys}
	if signed.none() {
		signed.keyless = g.keylessSigned(rel.bundle, pols.named)
	}
	return signed, nil
}

// keylessSigned reports whether a keyless CI identity of the policy signed the bundle.
func (g *Gate) keylessSigned(bundle []byte, named contract.TrustPolicy) bool {
	if g.opts.Keyless == nil {
		return false
	}
	return slices.ContainsFunc(named.CIIdentities, func(identity contract.TrustPolicyCIIdentitiesItem) bool {
		pin, ok := identityOf(identity)
		if !ok {
			return false
		}
		_, err := g.opts.Keyless(pin).Verify(bundle, dsse.PayloadTypeRelease)
		return err == nil
	})
}

// road checks the road the release came by against releases_from (rule 8): laptop needs a policy key's signature,
// ci a CI identity's, both either.
func road(policy contract.TrustPolicy, signed verified) error {
	switch policy.ReleasesFrom {
	case roadLaptop:
		if len(signed.keys) > 0 {
			return nil
		}
	case roadCI:
		if signed.ci() {
			return nil
		}
	default:
		return nil
	}
	return chain.Refuse(CodeRoad)
}

// staging admits a release for a test or strict environment: the environment must be one the current policy lists,
// the release must verify in its scope through an allowed road, and it must continue this server's one release chain
// with a rising sequence under a policy no older than the one the chain head named.
func (g *Gate) staging(rel releaseDoc, pols policies, rec record) (verified, error) {
	environment, ok := pols.current.Policy.Environments[g.opts.Environment]
	if !ok {
		return verified{}, chain.Refuse(CodeWrongEnvironment)
	}
	signed, err := g.signers(rel, pols, environment.Rules)
	if err != nil {
		return verified{}, err
	}
	if err := road(pols.current.Policy, signed); err != nil {
		return verified{}, err
	}
	sequence := rel.doc.Sequence
	again := sequence == rec.LastSequence && chain.DigestOf(rel.payload) == rec.LastDigest
	if (sequence <= rec.LastSequence && !again) || pols.named.Sequence < rec.PolicySequence {
		return verified{}, chain.Refuse(CodeSequenceOlder)
	}
	return signed, nil
}
