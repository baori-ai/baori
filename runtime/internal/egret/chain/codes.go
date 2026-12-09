package chain

import (
	"slices"
	"strconv"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/contract"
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

// The upload route codes of every /_baori/v1 route that takes a body: a path digest that is not the body's, a body
// that is not a signed bundle, another media type, and a signer the trust policy does not list.
const (
	CodeDigestMismatch   = "digest-mismatch"
	CodeBadBundle        = "bad-bundle"
	CodeWrongMediaType   = "wrong-media-type"
	CodeSignerNotTrusted = "signer-not-trusted"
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
		"policy-break-glass-chain", contract.CodePolicyCallsDuplicate, contract.CodePolicyCallsUnknownEnvironment,
		contract.CodePolicyRunsOverLimit,
	}
}

// The road codes (FR-11): the refusals of the runtime road routes, the server passkey, the Go live and widening pages,
// the viewing link, the plan limits, the team-of-two pause and the trimmed C9. Each has one sentence that says the fix,
// shared by the CLI, the MCP and the server pages.
const (
	CodeDesiredOutsidePolicy    = "desired-outside-policy"
	CodeDesiredOtherEnvironment = "desired-other-environment"
	CodeDesiredOtherServer      = "desired-other-server"
	CodeDesiredOldSequence      = "desired-old-sequence"
	CodeRootLowerSerial         = "root-lower-serial"
	CodeRootExpired             = "root-expired"
	CodeRootNotChained          = "root-not-chained"
	CodePeopleNotInPolicy       = "people-not-in-policy"
	CodeRollbackNotApproved     = "rollback-not-approved"
	CodeRollbackNotPerson       = "rollback-not-person"
	CodeRollbackOldSequence     = "rollback-old-sequence"
	CodeRollbackStale           = "rollback-stale"
	CodeRollbackPolicyChanged   = "rollback-policy-changed"
	CodePlanLimitEnvironments   = "plan-limit-environments"
	CodeKeyPausedRemoval        = "key-paused-removal"
	CodeGoLiveNoPasskey         = "golive-no-passkey"
	CodeGoLiveNotWaiting        = "golive-not-waiting"
	CodeWideningNotWaiting      = "widening-not-waiting"
	CodePasskeyNotRegistered    = "passkey-not-registered" //nolint:gosec // a refusal code, not a credential
	CodePasskeyChallengeSpent   = "passkey-challenge-spent"
	CodePasskeyRefused          = "passkey-refused"
	CodePasskeyEnrolCode        = "passkey-enrol-code" //nolint:gosec // a refusal code, not a credential
	CodeViewLinkUsed            = "view-link-used"
	CodeViewLinkExpired         = "view-link-expired"
	CodeViewLinkInQuery         = "view-link-in-query"
	CodeViewPersonNotInPolicy   = "view-person-not-in-policy"
	CodeViewLinkBad             = "view-link-bad"
	CodeC9FieldRefused          = "c9-field-refused"
	CodeStatementKeyOnly        = "statement-key-only"
	CodeStatementOld            = "statement-old"
	CodeStatementExpired        = "statement-expired"
)

// The codes of the first policy upload, the runtime pin, the pinned rollback, the server pull, the run log read, the
// retired changes view and the CI release (FR-5). Each has one sentence in sentences.go and a laptop code in codes.ts.
const (
	CodeFirstPolicyNoSetting       = "first-policy-no-setting"
	CodeFirstPolicyDigestMismatch  = "first-policy-digest-mismatch"
	CodeFirstPolicyAlreadyEnrolled = "first-policy-already-enrolled"
	CodeDeployPinMismatch          = "deploy-pin-mismatch"
	CodeRollbackTargetPulled       = "rollback-target-pulled"
	CodeRollbackExpired            = "rollback-expired"
	CodeRollbackNotServing         = "rollback-not-serving"
	CodePullNotPerson              = "pull-not-person"
	CodePullUnknownRelease         = "pull-unknown-release"
	CodePullServingRelease         = "pull-serving-release"
	CodePullExpired                = "pull-expired"
	CodePullPolicyChanged          = "pull-policy-changed"
	CodeRunLogUnsigned             = "run-log-unsigned"
	CodeRunLogNotAllowed           = "run-log-not-allowed"
	CodeRunLogExpired              = "run-log-expired"
	CodeRunLogReplay               = "run-log-replay"
	CodeViewLinkPurposeRetired     = "view-link-purpose-retired"
	CodeReleaseCIProduction        = "release-ci-production"
	CodeReleaseCIPrompt            = "release-ci-prompt"
	// The two codes review added to FR-19 and the pull: a desired state naming a pulled release, and a pull signed
	// while another release served.
	CodeDesiredReleasePulled = "desired-release-pulled"
	CodePullNotServing       = "pull-not-serving"
)

// The codes the egret unblock change adds: the refusals of the config version road (config-upload.json), of the
// location routes (location-upload.json), and of an Egret statement meant for another server or project. Each has
// one sentence in sentences.go.
const (
	CodeConfigInvalid             = "config-invalid"
	CodeConfigNotOwner            = "config-not-owner"
	CodeConfigOtherEnvironment    = "config-other-environment"
	CodeConfigUnknownEnvironment  = "config-unknown-environment"
	CodeConfigSequenceStale       = "config-sequence-stale"
	CodeConfigChainBroken         = "config-chain-broken"
	CodeConfigUnfit               = "config-unfit"
	CodeLocationNeedsPerson       = "location-needs-person"
	CodeLocationOtherLocation     = "location-other-location"
	CodeLocationOtherEnvironment  = "location-other-environment"
	CodeLocationRequestExpired    = "location-request-expired"
	CodeLocationRequestReplayed   = "location-request-replayed"
	CodeLocationDriverFailed      = "location-driver-failed"
	CodeStatementAudienceMismatch = "statement-audience-mismatch"
)

// UnblockCodes are the codes the egret unblock change adds, kept apart from the frozen FR-11 and FR-5 lists.
func UnblockCodes() []string {
	return []string{
		CodeConfigInvalid, CodeConfigNotOwner, CodeConfigOtherEnvironment, CodeConfigUnknownEnvironment,
		CodeConfigSequenceStale, CodeConfigChainBroken, CodeConfigUnfit, CodeLocationNeedsPerson,
		CodeLocationOtherLocation, CodeLocationOtherEnvironment, CodeLocationRequestExpired,
		CodeLocationRequestReplayed, CodeLocationDriverFailed, CodeStatementAudienceMismatch,
	}
}

// FR5Codes are the codes of FR-5, in the frozen spec's order, then the two review added. The TS side mirrors each one
// in codes.ts.
func FR5Codes() []string {
	return []string{
		CodeFirstPolicyNoSetting, CodeFirstPolicyDigestMismatch, CodeFirstPolicyAlreadyEnrolled, CodeDeployPinMismatch,
		CodeRollbackTargetPulled, CodeRollbackExpired, CodeRollbackNotServing, CodePullNotPerson,
		CodePullUnknownRelease, CodePullServingRelease, CodePullExpired, CodePullPolicyChanged, CodeRunLogUnsigned,
		CodeRunLogNotAllowed, CodeRunLogExpired, CodeRunLogReplay, CodeViewLinkPurposeRetired,
		CodeReleaseCIProduction, CodeReleaseCIPrompt, CodeDesiredReleasePulled, CodePullNotServing,
	}
}

// RoadCodes are the road codes of FR-11, in the frozen spec's order.
func RoadCodes() []string {
	return []string{
		CodeDesiredOutsidePolicy, CodeDesiredOtherEnvironment, CodeDesiredOtherServer, CodeDesiredOldSequence,
		CodeRootLowerSerial,
		CodeRootExpired, CodeRootNotChained, CodePeopleNotInPolicy, CodeRollbackNotApproved, CodeRollbackNotPerson,
		CodeRollbackOldSequence, CodeRollbackStale, CodeRollbackPolicyChanged, CodePlanLimitEnvironments,
		CodeKeyPausedRemoval, CodeGoLiveNoPasskey, CodeGoLiveNotWaiting, CodeWideningNotWaiting,
		CodePasskeyNotRegistered, CodePasskeyChallengeSpent, CodePasskeyRefused, CodePasskeyEnrolCode,
		CodeViewLinkUsed, CodeViewLinkExpired, CodeViewLinkInQuery, CodeViewPersonNotInPolicy, CodeViewLinkBad,
		CodeC9FieldRefused, CodeStatementKeyOnly, CodeStatementOld, CodeStatementExpired,
	}
}

// The release, approval and production codes of the release gate.
const (
	CodeReleaseDigestMismatch       = "release-digest-mismatch"
	CodeReleaseOutsidePolicy        = "release-outside-policy"
	CodeReleaseWrongEnvironment     = "release-wrong-environment"
	CodeReleaseTestKeyScope         = "release-test-key-scope"
	CodeReleaseRoad                 = "release-road"
	CodeReleaseSequenceOlder        = "release-sequence-older"
	CodeReleaseProjectionDiffers    = "release-projection-differs"
	CodeReleaseImageNotTarget       = "release-image-not-target"
	CodeApprovalSignerOutside       = "approval-signer-outside"
	CodeApprovalBinding             = "approval-binding"
	CodeApprovalReplayed            = "approval-replayed"
	CodeApprovalExpired             = "approval-expired"
	CodeProductionNoCosignature     = "production-no-cosignature"
	CodeProductionPresenceKeysShort = "production-presence-keys-short"
	CodeProductionBreakGlassHold    = "production-break-glass-hold"
	CodeProductionTwoPerson         = "production-two-person"
	CodeProductionAuthorUnmatched   = "production-author-unmatched"
)

// PlanLimitSentence is the sentence of plan-limit-environments with the plan's own number from
// limits.max_environments, never a number written here.
func PlanLimitSentence(maxEnvironments int64) string {
	return "Your plan allows " + strconv.FormatInt(maxEnvironments, 10) + " environments. Remove one or upgrade."
}

// ServerCodes are every code the server refuses with besides the upload route codes: the C10 chain codes, the
// desired-state policy codes, the release, approval and production codes of the release gate, the builder codes, the
// store code and the road codes.
func ServerCodes() []string {
	return slices.Concat(PolicyChainCodes(), []string{
		CodePolicyUnknown, "policy-sequence-mismatch",
		CodeReleaseDigestMismatch, CodeReleasePolicyUnknown, CodeReleaseOutsidePolicy, CodeReleaseWrongEnvironment,
		CodeReleaseTestKeyScope, CodeReleaseRoad, CodeReleaseSequenceOlder, CodeReleaseProjectionDiffers,
		CodeReleaseImageNotTarget,
		CodeApprovalSignerOutside, CodeApprovalBinding, CodeApprovalReplayed, CodeApprovalExpired,
		CodeProductionNoCosignature, CodeProductionPresenceKeysShort, CodeProductionBreakGlassHold,
		CodeProductionTwoPerson, CodeProductionAuthorUnmatched, CodePolicyExpired,
		"builder-sandbox-missing", CodeBuilderBusy, "builder-timeout", "builder-quota", "builder-host-refused",
		"builder-env-read", "builder-secret-read", "builder-disk-low", "builder-scratch-full", "builder-failed",
		"builder-host-reachable",
		CodeStateNotWritable,
	}, RoadCodes())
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
