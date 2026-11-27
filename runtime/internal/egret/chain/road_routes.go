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
	codes[http.StatusForbidden] = []string{CodePullNotPerson}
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
