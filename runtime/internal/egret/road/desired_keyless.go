package road

import (
	"bytes"
	"encoding/json"
	"net/http"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/dsse/keyless"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/gate"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// The codes a keyless desired state is refused with (gap 1c). Both fail closed and answer 403 with a next step.
const (
	// CodeDesiredCIIdentityMissing: the policy in force pins no keyless CI identity for test environments, or the
	// server has no keyless verifier.
	CodeDesiredCIIdentityMissing = "desired-ci-identity-missing"
	// CodeDesiredKeylessUnverified: the bundle does not verify against the trusted root in force and a pinned
	// identity, its payload is not the desired state's, or it names an environment a CI identity may not sign for.
	CodeDesiredKeylessUnverified = "desired-keyless-unverified"
)

// The fields a refusal names its code and its sentence in.
const (
	keyCode     = "code"
	keySentence = "sentence"
)

// keylessSentences say the next step for each keyless code.
func keylessSentences() map[string]string {
	return map[string]string{
		CodeDesiredCIIdentityMissing: "The trust policy in force pins no keyless CI identity for test environments, " +
			"so this keyless desired state cannot be checked. Add the CI identity to the trust policy, send it with " +
			"baori policy:send, then run the release again.",
		CodeDesiredKeylessUnverified: "The keyless signature on the desired state does not verify against the " +
			"trusted root in force and the CI identity the trust policy pins, or it is for an environment CI may not " +
			"release to. Run baori release --ci again from the pinned workflow, for a test environment.",
	}
}

// keylessSigned verifies the keyless Sigstore bundle sent beside the desired state: against every keyless CI
// identity the policy in force pins for test environments, on a test environment of that policy only, and its
// payload must equal the desired envelope's. It gives who signed, as the CI kind, or the refusal code.
func (h desiredHandler) keylessSigned(bundle, payload []byte, environment string) (seams.SignedBy, string) {
	current, found, err := h.o.Policies.Current()
	if err != nil {
		return seams.SignedBy{}, chain.CodeStateNotWritable
	}
	var policy contract.TrustPolicy
	if !found || json.Unmarshal(current.Payload, &policy) != nil {
		return seams.SignedBy{}, chain.CodeDesiredOutsidePolicy
	}
	identities := pinnedKeyless(policy)
	if len(identities) == 0 || h.o.Keyless == nil {
		return seams.SignedBy{}, CodeDesiredCIIdentityMissing
	}
	if rules, named := policy.Environments[environment]; !named || rules.Rules != chain.ScopeTest {
		return seams.SignedBy{}, CodeDesiredKeylessUnverified
	}
	subject, ok := h.verifiedBy(identities, bundle, payload)
	if !ok {
		return seams.SignedBy{}, CodeDesiredKeylessUnverified
	}
	return seams.SignedBy{
		KeyIDs: []string{subject}, Kind: seams.SignerCI, PolicyDigest: current.Digest, PolicySequence: policy.Sequence,
		Policy: policy,
	}, ""
}

// verifiedBy gives the subject URI of the first pinned identity the bundle verifies under with the desired payload.
func (h desiredHandler) verifiedBy(identities []keyless.Identity, bundle, payload []byte) (string, bool) {
	for _, identity := range identities {
		verified, err := h.o.Keyless(identity).Verify(bundle, dsse.PayloadTypeC9DesiredState)
		if err == nil && bytes.Equal(verified, payload) {
			return identity.SubjectURI, true
		}
	}
	return "", false
}

// pinnedKeyless are the keyless pins of the policy's CI identities that sign for test environments: GitHub and GitLab
// on their repository ids, CircleCI on one organisation's issuer and its project and pipeline definition, Buildkite on
// its issuer and its organisation and pipeline, as gate.KeylessIdentityOf reads them. A wildcard issuer pins nothing.
func pinnedKeyless(policy contract.TrustPolicy) []keyless.Identity {
	var pinned []keyless.Identity
	for _, identity := range policy.CIIdentities {
		if pin, ok := gate.KeylessIdentityOf(identity); ok && slices.Contains(identity.Scope, chain.ScopeTest) {
			pinned = append(pinned, pin)
		}
	}
	return pinned
}

// refuseDesired answers a refusal: a keyless code with 403 and its own sentence, any other by the route.
func (h desiredHandler) refuseDesired(w http.ResponseWriter, route chain.Route, code string) {
	sentence, keyed := keylessSentences()[code]
	if !keyed {
		h.refuse(w, route, code)
		return
	}
	h.answer(w, http.StatusForbidden, map[string]string{keyCode: code, keySentence: sentence})
}
