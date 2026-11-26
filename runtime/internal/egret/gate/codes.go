// Package gate is the connector's release gate (C10 rules 4 to 9, 14, 15 and 17): it admits the release a verified
// desired state names only when the trust policy allows it. A staging or test release must verify under the policy
// it names, in the scope its environment's rules set, through the road the policy allows, with a rising sequence in
// this server's one release chain, and the projection re-derived from the image must equal the release's. Production
// also needs a co-signature by a production presence key of the current policy and a production approval statement,
// with the two-person rule when the policy sets it. Every refusal is a chain.Refuse with its named code, so
// apply.Pipeline counts it by class in observed state, and every approval and refused release is audited.
package gate

import (
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// The release, approval and production codes of the gate, as chain.ServerCodes lists them.
const (
	CodeDigestMismatch    = "release-digest-mismatch"
	CodeOutsidePolicy     = "release-outside-policy"
	CodeWrongEnvironment  = "release-wrong-environment"
	CodeTestKeyScope      = "release-test-key-scope"
	CodeRoad              = "release-road"
	CodeSequenceOlder     = "release-sequence-older"
	CodeProjectionDiffers = "release-projection-differs"
	CodeImageNotTarget    = "release-image-not-target"
	CodeSignerOutside     = "approval-signer-outside"
	CodeBinding           = "approval-binding"
	CodeReplayed          = "approval-replayed"
	CodeExpired           = "approval-expired"
	CodeNoCosignature     = "production-no-cosignature"
	CodePresenceKeysShort = "production-presence-keys-short"
	CodeTwoPerson         = "production-two-person"
	CodeAuthorUnmatched   = "production-author-unmatched"
	CodeBreakGlassHold    = "production-break-glass-hold"
	CodePolicyUnknown     = chain.CodeReleasePolicyUnknown
	CodePolicyExpired     = chain.CodePolicyExpired
)

// Production is the environment name production releases run in. Every other environment is one the trust policy
// lists with its rules, test or strict.
const Production = "production"

// The environment rules of a trust policy and the roads a release may come by.
const (
	rulesTest   = "test"
	rulesStrict = "strict"
	roadLaptop  = "laptop"
	roadCI      = "ci"
)

// Codes lists every code the gate refuses with, so a test can check each has its sentence.
func Codes() []string {
	return []string{
		CodeDigestMismatch, CodePolicyUnknown, CodeOutsidePolicy, CodeWrongEnvironment, CodeTestKeyScope,
		CodeRoad, CodeSequenceOlder, CodeProjectionDiffers, CodeImageNotTarget, CodeSignerOutside, CodeBinding,
		CodeReplayed, CodeExpired, CodeNoCosignature, CodePresenceKeysShort, CodeBreakGlassHold, CodeTwoPerson,
		CodeAuthorUnmatched, CodePolicyExpired,
	}
}
