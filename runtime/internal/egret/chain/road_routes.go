package chain

import (
	"net/http"
	"slices"
)

// The road routes FR-5 adds beside routes.go: a person's pull of an approved release, signed with a presence key in a
// DSSE body, and the signed read of an environment's run log. Each sits behind Limit with the per-caller limiter.
const (
	PullPattern   = "PUT /_baori/v1/releases/{digest}/pull"
	RunLogPattern = "POST /_baori/v1/environments/{environment}/run-log"
)

// The body limits of pull-request.json and run-log-read.json (x-baori-max-body-bytes): 64 KiB each.
const (
	PullMaxBody   int64 = 64 << 10
	RunLogMaxBody int64 = 64 << 10
)

// PullRoute is PUT /_baori/v1/releases/{digest}/pull, the route of pull-request.json.
func PullRoute() Route {
	codes := bodyCodes()
	codes[http.StatusForbidden] = []string{CodeSignerNotTrusted, CodePullNotPerson}
	codes[http.StatusConflict] = []string{
		CodePullUnknownRelease, CodePullServingRelease, CodePullExpired, CodePullPolicyChanged, CodePullNotServing,
	}
	return Route{Pattern: PullPattern, Param: paramDigest, MaxBody: PullMaxBody, Codes: codes}
}

// RunLogRoute is POST /_baori/v1/environments/{environment}/run-log, the route of run-log-read.json.
func RunLogRoute() Route {
	codes := bodyCodes()
	codes[http.StatusForbidden] = []string{CodeRunLogUnsigned, CodeRunLogNotAllowed}
	codes[http.StatusConflict] = []string{CodeRunLogExpired, CodeRunLogReplay}
	return Route{Pattern: RunLogPattern, Param: paramEnvironment, MaxBody: RunLogMaxBody, Codes: codes}
}

// RollbackPinnedCodes are the 409 codes the pinned rollback adds to the rollback route: a pulled target, an expired
// request and a serving release that changed after the person signed.
func RollbackPinnedCodes() []string {
	return []string{CodeRollbackTargetPulled, CodeRollbackExpired, CodeRollbackNotServing}
}

// PolicyUploadRoute is the policy route as the policy handler answers it: PolicyRoute with the first policy codes. A
// first policy without the install setting or with another digest is 403; any first policy on an enrolled server is
// 409.
func PolicyUploadRoute() Route {
	route := PolicyRoute()
	route.Codes[http.StatusForbidden] = slices.Concat(route.Codes[http.StatusForbidden],
		[]string{CodeFirstPolicyNoSetting, CodeFirstPolicyDigestMismatch})
	route.Codes[http.StatusConflict] = slices.Concat(route.Codes[http.StatusConflict],
		[]string{CodeFirstPolicyAlreadyEnrolled})
	return route
}

// ConfigRoute is PUT /_baori/v1/environments/{environment}/config, the route of config-upload.json.
func ConfigRoute() Route {
	codes := bodyCodes()
	codes[http.StatusBadRequest] = append(codes[http.StatusBadRequest], CodeConfigInvalid)
	codes[http.StatusForbidden] = []string{CodeSignerNotTrusted, CodeKeyPausedRemoval, CodeConfigNotOwner}
	codes[http.StatusConflict] = []string{
		CodeConfigOtherEnvironment, CodeConfigUnknownEnvironment, CodeConfigSequenceStale, CodeConfigChainBroken,
		CodeConfigUnfit,
	}
	return Route{Pattern: ConfigPattern, Param: paramEnvironment, MaxBody: ConfigMaxBody, Codes: codes}
}

// LocationRoute is PUT /_baori/v1/locations/{location}, the create route of location-upload.json.
func LocationRoute() Route {
	return Route{Pattern: LocationPattern, Param: LocationParam, MaxBody: LocationMaxBody, Codes: locationCodes()}
}

// LocationDeployPattern is the gate deploy route of location-upload.json: a desired state for an environment already
// attached to the location, its body the same as desired-upload.json.
const LocationDeployPattern = "PUT /_baori/v1/locations/{location}/environments/{environment}/desired"

// The gate deploy codes: no customer role is set, the customer's role refused the assume, and the environment is not
// attached to the location. A failed cloud step is location-driver-failed.
const (
	CodeLocationRoleMissing = "location-role-missing"
	CodeLocationRoleRefused = "location-role-refused"
	CodeLocationNotAttached = "location-environment-not-attached"
)

// The owner codes: two locations hold one environment, so neither may change it, and an environment made before
// environments had an owner, which a person claims once.
const (
	CodeLocationShared    = "location-environment-shared"
	CodeLocationUnclaimed = "location-environment-unclaimed"
)

// The image key codes of the deploy route: the gate has no key to check an image with, and the image was signed with
// another key than the gate's.
const (
	CodeGateImageKeyMissing = "gate-image-key-missing"
	CodeGateImageKeyWrong   = "gate-image-key-wrong"
)

// CodeDesiredOtherLocation answers a desired state for another place: a gate takes only one that names its location,
// and a plain server only one that names none.
const CodeDesiredOtherLocation = "desired-other-location"

// The two run codes the deploy route answers 409: an action off the gate's list (pull, verify-image, start, replace,
// health, report), and a passing failure the next sync tries again. They are the codes egret.CodeActionOffList and
// apply.CodeRetry name.
const (
	CodeActionOffList = "action-off-list"
	CodeRetryNextSync = "retry-next-sync"
)

// GateCodes are the codes the location gate's role and deploy add, each with its own sentence.
func GateCodes() []string {
	return []string{
		CodeLocationRoleMissing, CodeLocationRoleRefused, CodeLocationNotAttached, CodeActionOffList, CodeRetryNextSync,
		CodeLocationShared, CodeLocationUnclaimed, CodeGateImageKeyMissing, CodeGateImageKeyWrong,
		CodeGatePinLimit, CodeDesiredOtherLocation,
	}
}

// LocationDeployRoute is PUT /_baori/v1/locations/{location}/environments/{environment}/desired. It answers the
// desired-upload refusals with the release gate's approval, production and release codes, the gate deploy codes, and
// 502 when the cloud step failed. Its Param is the environment; the location is the LocationParam path value.
func LocationDeployRoute() Route {
	route := DesiredRoute()
	route.Pattern = LocationDeployPattern
	route.Codes[http.StatusForbidden] = slices.Concat(route.Codes[http.StatusForbidden], []string{
		CodeApprovalSignerOutside, CodeApprovalBinding, CodeApprovalReplayed, CodeApprovalExpired,
		CodeProductionNoCosignature, CodeProductionPresenceKeysShort, CodeProductionBreakGlassHold,
		CodeProductionTwoPerson, CodeProductionAuthorUnmatched, CodePolicyExpired, CodeLocationRoleMissing,
		CodeLocationRoleRefused,
	})
	route.Codes[http.StatusConflict] = slices.Concat(route.Codes[http.StatusConflict], []string{
		CodeReleaseDigestMismatch, CodeReleasePolicyUnknown, CodeReleaseOutsidePolicy, CodeReleaseWrongEnvironment,
		CodeReleaseTestKeyScope, CodeReleaseRoad, CodeReleaseSequenceOlder, CodeReleaseProjectionDiffers,
		CodeReleaseImageNotTarget, CodeLocationNotAttached, CodeLocationShared, CodeGateImageKeyMissing,
		CodeGateImageKeyWrong, CodeGatePinLimit, CodeActionOffList, CodeRetryNextSync,
	})
	route.Codes[http.StatusBadGateway] = []string{CodeLocationDriverFailed}
	return route
}

// LocationOperationsPattern is the operations route of gate-upload.json: one signed gate request for one operation.
const LocationOperationsPattern = "POST /_baori/v1/locations/{location}/operations"

// The codes the operations route adds, each with its own sentence.
const (
	CodeGateOperationNotOffered = "gate-operation-not-offered"
	CodeGateCallerNotAllowed    = "gate-caller-not-allowed"
	CodeGateEgretAccessEnded    = "gate-egret-access-ended"
	CodeGateOtherServer         = "gate-other-server"
	CodeGateRequestExpired      = "gate-request-expired"
	CodeGateRequestReplayed     = "gate-request-replayed"
	CodeGateRequestOld          = "gate-request-old"
	CodeGateIdempotencyMismatch = "gate-idempotency-mismatch"
	CodeGateRunsWaiting         = "gate-runs-waiting"
	CodeGatePinLimit            = "gate-pin-limit"
)

// OperationCodes are the codes the operations route adds.
func OperationCodes() []string {
	return []string{
		CodeGateOperationNotOffered, CodeGateCallerNotAllowed, CodeGateEgretAccessEnded, CodeGateOtherServer,
		CodeGateRequestExpired, CodeGateRequestReplayed, CodeGateRequestOld, CodeGateIdempotencyMismatch,
		CodeGateRunsWaiting, CodeGatePinLimit,
	}
}

// LocationOperationsRoute is POST /_baori/v1/locations/{location}/operations, the route of gate-upload.json.
func LocationOperationsRoute() Route {
	codes := bodyCodes()
	codes[http.StatusForbidden] = []string{
		CodeSignerNotTrusted, CodeGateOperationNotOffered, CodeGateCallerNotAllowed, CodeGateEgretAccessEnded,
		CodeLocationNeedsPerson, CodeLocationRoleMissing, CodeLocationRoleRefused,
	}
	codes[http.StatusConflict] = []string{
		CodeGateOtherServer, CodeLocationOtherLocation, CodeLocationNotAttached, CodeLocationShared,
		CodeLocationUnclaimed, CodeGateRequestExpired, CodeGateRequestReplayed, CodeGateRequestOld,
		CodeGateIdempotencyMismatch, CodeGateRunsWaiting, CodeGatePinLimit,
	}
	codes[http.StatusBadGateway] = []string{CodeLocationDriverFailed}
	return Route{Pattern: LocationOperationsPattern, Param: LocationParam, MaxBody: LocationMaxBody, Codes: codes}
}

// LocationEnvironmentRoute is PUT /_baori/v1/locations/{location}/environments/{environment}, the attach route of
// location-upload.json. Its Param is the environment; the location is the LocationParam path value.
func LocationEnvironmentRoute() Route {
	codes := locationCodes()
	codes[http.StatusConflict] = append(codes[http.StatusConflict], CodeLocationShared, CodeLocationUnclaimed)
	return Route{
		Pattern: LocationEnvironmentPattern, Param: paramEnvironment, MaxBody: LocationMaxBody, Codes: codes,
	}
}

// CompareRoute is POST /_baori/v1/compare: the production column of the comparison, opened only through a viewing
// link of purpose compare. It answers the refusals of view-link.json.
func CompareRoute() Route {
	route := ViewRoute()
	route.Pattern = ComparePattern
	return route
}

// SamplesRoute is POST /_baori/v1/samples: the shadow sample runs, opened only through a viewing link of purpose
// samples. It answers the refusals of view-link.json.
func SamplesRoute() Route {
	route := ViewRoute()
	route.Pattern = SamplesPattern
	return route
}

// locationCodes are the refusals of both location routes; no customer role or a role that refused the assume is 403,
// and a cloud step that failed is 502.
func locationCodes() map[int][]string {
	codes := bodyCodes()
	codes[http.StatusForbidden] = []string{
		CodeSignerNotTrusted, CodeLocationNeedsPerson, CodeLocationRoleMissing, CodeLocationRoleRefused,
	}
	codes[http.StatusConflict] = []string{
		CodeLocationOtherLocation, CodeLocationOtherEnvironment, CodeLocationRequestExpired,
		CodeLocationRequestReplayed,
	}
	codes[http.StatusBadGateway] = []string{CodeLocationDriverFailed}
	return codes
}
