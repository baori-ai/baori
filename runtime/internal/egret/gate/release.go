package gate

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/policy"
)

// releaseDoc is the release a desired state names: its exact bundle and payload, the parsed document, its raw
// projection and the key ids its envelope's signatures claim, in envelope order. A claimed key id is only a hint:
// stagingSigner takes the first one whose signature verified.
type releaseDoc struct {
	bundle     []byte
	payload    []byte
	doc        contract.Release
	projection json.RawMessage
	claimed    []string
}

// The doc_type of a release and the major schema version this gate reads.
const (
	releaseDocType = "baori.release"
	releaseMajor   = "1."
)

// policies are the policy in force and the policy the release names, which is the same or the earlier one its
// sequence was first admitted under, kept to what the current policy still trusts, with the named policy's digest.
type policies struct {
	current policy.Current
	named   contract.TrustPolicy
	digest  string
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
	if json.Unmarshal(payload, &doc) != nil || json.Unmarshal(payload, &raw) != nil || !isRelease(doc) {
		return releaseDoc{}, chain.Refuse(CodeOutsidePolicy)
	}
	claimed := make([]string, 0, len(envelope.Signatures))
	for _, signature := range envelope.Signatures {
		claimed = append(claimed, signature.KeyID)
	}
	return releaseDoc{bundle: bundle, payload: payload, doc: doc, projection: raw.Projection, claimed: claimed}, nil
}

// isRelease reports whether a payload reads as a release of the major version this gate knows, with a sequence.
func isRelease(doc contract.Release) bool {
	return doc.DocType == releaseDocType && strings.HasPrefix(doc.SchemaVersion, releaseMajor) && doc.Sequence > 0
}

// policiesOf reads the policy in force and the policy the release names: the current one, or the earlier one this
// server first admitted the same release sequence under (rule 4), kept to the keys and CI identities the current
// policy still lists unchanged. A release naming no policy is checked against the current one. A policy this server
// has not received refuses with release-policy-unknown, which a later baori policy:send lifts; any other earlier
// policy is release-outside-policy.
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
		return policies{current: current, named: current.Policy, digest: current.Signed.Digest}, nil
	}
	digest := string(*doc.TrustPolicy)
	signed, ok, err := g.opts.Policies.Accepted(digest)
	if err != nil {
		return policies{}, fmt.Errorf("reading the policy the release names: %w", err)
	}
	if !ok {
		return policies{}, chain.Refuse(CodePolicyUnknown)
	}
	if err := g.admits(doc.Sequence, digest); err != nil {
		return policies{}, err
	}
	named, err := g.chain.Parse(signed.Payload)
	if err != nil {
		return policies{}, fmt.Errorf("reading the policy the release names: %w", err)
	}
	return policies{current: current, named: policy.StillTrusted(named, current), digest: digest}, nil
}

// admits refuses an earlier policy a release names unless its sequence was first admitted under it here
// (release-outside-policy). With no pins bound, no earlier policy is admitted.
func (g *Gate) admits(sequence int64, named string) error {
	if g.opts.Pins == nil {
		return chain.Refuse(CodeOutsidePolicy)
	}
	ok, err := g.opts.Pins.Admits(g.opts.Environment, sequence, named)
	if err != nil {
		return fmt.Errorf("reading the policy pin of release sequence %d: %w", sequence, err)
	}
	if !ok {
		return chain.Refuse(CodeOutsidePolicy)
	}
	return nil
}

// signers verifies the release under the policy it names for the rules of an environment. A strict environment takes
// strict keys alone; a release only a test key or a CI identity signed is release-test-key-scope there. A test
// environment takes test and strict keys and the CI identities. No signer at all is release-outside-policy. A key or a
// CI identity the current policy no longer lists in that scope never counts.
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

// strictSigners verifies the release under the strict keys of the named policy. A CI signature never counts for the
// strict scope, but it still shows the road the release came by. A release that only a test key or a CI identity
// signed is release-test-key-scope.
func (g *Gate) strictSigners(rel releaseDoc, pols policies) (verified, error) {
	keys, err := keysOf(rel.bundle, pols, []string{chain.ScopeStrict})
	if err != nil {
		return verified{}, err
	}
	all, err := g.anySigner(rel, pols)
	if err != nil {
		return verified{}, err
	}
	if len(keys) > 0 {
		return verified{keys: keys, ciKeys: all.ciKeys, keyless: all.keyless}, nil
	}
	if !all.none() {
		return verified{}, chain.Refuse(CodeTestKeyScope)
	}
	return verified{}, chain.Refuse(CodeOutsidePolicy)
}

// anySigner verifies the release under every key and CI identity the named policy lists for test environments that
// the current policy still lists. A keyless CI identity is checked whether or not a key signed too.
func (g *Gate) anySigner(rel releaseDoc, pols policies) (verified, error) {
	keys, err := keysOf(rel.bundle, pols, []string{chain.ScopeStrict, chain.ScopeTest})
	if err != nil {
		return verified{}, err
	}
	set, err := ciKeySet(pols)
	if err != nil {
		return verified{}, chain.Refuse(CodeOutsidePolicy)
	}
	ciKeys, err := signedUnder(rel.bundle, set, dsse.PayloadTypeRelease)
	if err != nil {
		return verified{}, err
	}
	return verified{keys: keys, ciKeys: ciKeys, keyless: g.keylessSigned(rel.bundle, pols)}, nil
}

// keylessSigned reports whether a keyless CI identity of the named policy that the current policy still lists signed
// the bundle.
func (g *Gate) keylessSigned(bundle []byte, pols policies) bool {
	if g.opts.Keyless == nil {
		return false
	}
	return slices.ContainsFunc(pols.named.CIIdentities, func(identity contract.TrustPolicyCIIdentitiesItem) bool {
		pin, ok := identityOf(identity)
		if !ok || !ciTrusted(identity, pols.current.Policy) {
			return false
		}
		_, err := g.opts.Keyless(pin).Verify(bundle, dsse.PayloadTypeRelease)
		return err == nil
	})
}

// stagingSigner is who signed the staging release: a keyless CI identity, else the first signature in envelope order
// whose key verified under the policy. A key id an envelope only claims, with no signature that verified, is never
// the staging signer. It gives the key id, "" for a keyless CI identity.
func stagingSigner(rel releaseDoc, signed verified) string {
	if signed.keyless {
		return ""
	}
	for _, id := range rel.claimed {
		if slices.Contains(signed.keys, id) || slices.Contains(signed.ciKeys, id) {
			return id
		}
	}
	return ""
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
	if !continues(rel, pols, rec) {
		return verified{}, chain.Refuse(CodeSequenceOlder)
	}
	return signed, nil
}

// continues reports whether a release continues this server's release chain: the head again, or a higher sequence
// under a policy no older than the head's. The release right after the head must name the head as its previous, so
// the chain never forks.
func continues(rel releaseDoc, pols policies, rec record) bool {
	sequence := rel.doc.Sequence
	if sequence == rec.LastSequence && chain.DigestOf(rel.payload) == rec.LastDigest {
		return true
	}
	if sequence <= rec.LastSequence || pols.named.Sequence < rec.PolicySequence {
		return false
	}
	if sequence != rec.LastSequence+1 || rec.LastDigest == "" {
		return true
	}
	return rel.doc.Previous != nil && string(*rel.doc.Previous) == rec.LastDigest
}
