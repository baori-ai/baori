package chain

import (
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/egret"
)

// The codes a caller branches on by name: a desired state naming a policy the server has not received, a store that
// cannot write, and the route codes of a chain refusal and of a body over its route's limit.
const (
	CodePolicyUnknown        = "policy-unknown"
	CodeReleasePolicyUnknown = "release-policy-unknown"
	CodeBuilderBusy          = "builder-busy"
	CodeStateNotWritable     = "state-not-writable"
	CodeChainRefused         = "chain-refused"
	CodeBodyTooLarge         = "body-too-large"
	CodeTooManyUploads       = "too-many-uploads"
	CodePolicyExpired        = "production-policy-expired"
)

// The refusal classes observed state counts the server codes under.
const (
	ClassPolicy   = "policy"
	ClassRelease  = "release"
	ClassApproval = "approval"
)

// PolicyChainCodes are the C10 chain codes a trust policy upload is refused with, carried in chain_code of a 409.
func PolicyChainCodes() []string {
	return []string{
		"policy-signer-outside", "policy-signatures-short", "policy-sequence-skipped", "policy-previous-mismatch",
		"policy-expiry-too-long", "policy-key-removed", "policy-widening-one-signature",
		"policy-strict-without-presence", "policy-presence-keys-short", "policy-ci-name-only", "policy-ci-not-staging",
		"policy-test-key-change", "policy-remove-needs-two", "policy-webmail-domain", "policy-person-unbound",
		"policy-break-glass-chain",
	}
}

// ServerCodes are every code the server refuses with besides the route codes: the C10 chain codes, the desired-state
// policy codes, the release, approval and production codes of the release gate, the builder codes and the store code.
func ServerCodes() []string {
	return slices.Concat(PolicyChainCodes(), []string{
		CodePolicyUnknown, "policy-sequence-mismatch",
		"release-digest-mismatch", CodeReleasePolicyUnknown, "release-outside-policy", "release-wrong-environment",
		"release-test-key-scope", "release-road", "release-sequence-older", "release-projection-differs",
		"release-image-not-target",
		"approval-signer-outside", "approval-binding", "approval-replayed", "approval-expired",
		"production-no-cosignature", "production-presence-keys-short", "production-break-glass-hold",
		"production-two-person", "production-author-unmatched", CodePolicyExpired,
		"builder-sandbox-missing", CodeBuilderBusy, "builder-timeout", "builder-quota", "builder-host-refused",
		"builder-env-read", "builder-secret-read", "builder-disk-low", "builder-scratch-full", "builder-failed",
		CodeStateNotWritable,
	})
}

// Refuse is the refusal of a server code as the error a seam returns, so apply.Pipeline reads its code with
// errors.As and counts it by class.
func Refuse(code string) error {
	return egret.Refusal{Code: code}
}

// IsChainCode reports whether a code is one of the C10 chain codes.
func IsChainCode(code string) bool {
	return slices.Contains(PolicyChainCodes(), code)
}

// Passing reports whether a refusal is lifted by a later step on this server rather than by a new desired state: a
// policy the person has not sent yet, a release naming such a policy, a busy builder, or a store that could not
// write. The same desired state is tried again on the next sync.
func Passing(code string) bool {
	return slices.Contains([]string{CodePolicyUnknown, CodeReleasePolicyUnknown, CodeBuilderBusy, CodeStateNotWritable},
		code)
}

// ClassOf is the refusal class observed state counts a server code under: a policy code under policy, a release or
// builder code under release, an approval or production code under approval. Any other code has no chain class and
// gives false.
func ClassOf(code string) (string, bool) {
	switch {
	case strings.HasPrefix(code, "policy-"):
		return ClassPolicy, true
	case strings.HasPrefix(code, "release-"), strings.HasPrefix(code, "builder-"):
		return ClassRelease, true
	case strings.HasPrefix(code, "approval-"), strings.HasPrefix(code, "production-"):
		return ClassApproval, true
	default:
		return "", false
	}
}
