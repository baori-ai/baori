package chain

import (
	"net/http"
	"regexp"
	"slices"
)

// The /_baori/v1 routes the connector serves on its own server, path-routed behind the server's TLS front and never
// through the guard: a signed trust policy straight from the person's laptop, and a release's source archive. The
// patterns are http.ServeMux patterns; the path value names are the schemas' parameter names.
const (
	PolicyPattern = "PUT /_baori/v1/policies/{digest}"
	SourcePattern = "PUT /_baori/v1/sources/{source_digest}"
)

// The body limits of policy-upload.json and source-upload.json (x-baori-max-body-bytes): 256 KiB for a policy bundle
// and 2 GiB for a source archive.
const (
	PolicyMaxBody int64 = 256 << 10
	SourceMaxBody int64 = 2 << 30
)

// The routes of the runtime road, the passkey pages and the viewing link (FR-10). Each sits behind Limit with the
// per-caller limiter. ViewLinkHeader is the one header the viewing link travels in; a link in the query is refused.
const (
	DesiredPattern      = "PUT /_baori/v1/environments/{environment}/desired"
	TrustedRootPattern  = "PUT /_baori/v1/trusted-roots/{digest}"
	PeoplePattern       = "PUT /_baori/v1/people/{digest}"
	RollbackPattern     = "PUT /_baori/v1/environments/{environment}/rollback"
	ApprovedPattern     = "GET /_baori/v1/environments/{environment}/approved"
	FixItPattern        = "GET /_baori/v1/environments/{environment}/fix-it"
	GoLivePagePattern   = "GET /_baori/v1/go-live/{release_digest}"
	GoLivePattern       = "POST /_baori/v1/go-live/{release_digest}"
	WideningPagePattern = "GET /_baori/v1/widening/{digest}"
	WideningShowPattern = "POST /_baori/v1/widening/{digest}/show"
	WideningPattern     = "POST /_baori/v1/widening/{digest}"
	PasskeyEnrolPage    = "GET /_baori/v1/passkeys/new"  //nolint:gosec // a route pattern, not a credential
	PasskeyEnrolPattern = "POST /_baori/v1/passkeys/new" //nolint:gosec // a route pattern, not a credential
	ChallengePattern    = "POST /_baori/v1/passkeys/challenge"
	ViewPagePattern     = "GET /_baori/v1/view"
	ViewPattern         = "POST /_baori/v1/view"
	ViewLinkHeader      = "Baori-View-Link"
)

// The routes the egret unblock change adds (FR-3): a signed config version of one environment (config-upload.json),
// a signed location request that creates a location and attaches an environment to it (location-upload.json), and
// the comparison and shadow samples pages, each opened only through a viewing link of its own purpose
// (view-link.json). LocationParam is the path value naming the location.
const (
	ConfigPattern              = "PUT /_baori/v1/environments/{environment}/config"
	LocationPattern            = "PUT /_baori/v1/locations/{location}"
	LocationEnvironmentPattern = "PUT /_baori/v1/locations/{location}/environments/{environment}"
	ComparePagePattern         = "GET /_baori/v1/compare"
	ComparePattern             = "POST /_baori/v1/compare"
	SamplesPagePattern         = "GET /_baori/v1/samples"
	SamplesPattern             = "POST /_baori/v1/samples"
	LocationParam              = "location"
)

// The body limits of config-upload.json and location-upload.json (x-baori-max-body-bytes): 256 KiB for a config
// version and 64 KiB for a location request.
const (
	ConfigMaxBody   int64 = 256 << 10
	LocationMaxBody int64 = 64 << 10
)

// The body limits of the road schemas (x-baori-max-body-bytes): 1 MiB for a desired upload and a trusted root, 64 KiB
// for a people document and a rollback request, and 16 KiB for anything a server page posts.
const (
	DesiredMaxBody  int64 = 1 << 20
	RootMaxBody     int64 = 1 << 20
	PeopleMaxBody   int64 = 64 << 10
	RollbackMaxBody int64 = 64 << 10
	PageMaxBody     int64 = 16 << 10
)

// The path value names of the routes: a digest or an environment.
const (
	paramDigest      = "digest"
	paramEnvironment = "environment"
)

// The upload limits per route: at most 6 uploads a minute per caller and 2 in flight per server.
const (
	UploadsPerMinute = 6
	UploadsInFlight  = 2
)

// digestPattern is the path digest a route checks before any storage lookup.
var digestPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// environmentPattern is the path environment a route checks before any lookup, the environment name of the schemas.
var environmentPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// Route is one /_baori/v1 route: its pattern, the path value holding the digest, the body limit and the route codes
// each refusal status answers with, as the schema's x-baori-refusals lists them.
type Route struct {
	Pattern string
	Param   string
	MaxBody int64
	Codes   map[int][]string
}

// PolicyRoute is PUT /_baori/v1/policies/{digest}, the route of policy-upload.json.
func PolicyRoute() Route {
	codes := uploadCodes()
	codes[http.StatusConflict] = []string{CodeChainRefused}
	return Route{Pattern: PolicyPattern, Param: paramDigest, MaxBody: PolicyMaxBody, Codes: codes}
}

// SourceRoute is PUT /_baori/v1/sources/{source_digest}, the route of source-upload.json.
func SourceRoute() Route {
	return Route{Pattern: SourcePattern, Param: "source_digest", MaxBody: SourceMaxBody, Codes: uploadCodes()}
}

// DesiredRoute is PUT /_baori/v1/environments/{environment}/desired, the route of desired-upload.json.
func DesiredRoute() Route {
	codes := bodyCodes()
	codes[http.StatusForbidden] = []string{CodeSignerNotTrusted, CodeDesiredOutsidePolicy, CodeKeyPausedRemoval}
	codes[http.StatusConflict] = []string{
		CodeDesiredOtherEnvironment, CodeDesiredOtherServer, CodeDesiredOtherLocation, CodeDesiredOldSequence,
		CodePlanLimitEnvironments, CodeDesiredReleasePulled,
	}
	return Route{Pattern: DesiredPattern, Param: paramEnvironment, MaxBody: DesiredMaxBody, Codes: codes}
}

// TrustedRootRoute is PUT /_baori/v1/trusted-roots/{digest}, the route of trusted-root-upload.json.
func TrustedRootRoute() Route {
	codes := uploadCodes()
	delete(codes, http.StatusForbidden)
	codes[http.StatusConflict] = []string{CodeRootLowerSerial, CodeRootExpired, CodeRootNotChained}
	return Route{Pattern: TrustedRootPattern, Param: paramDigest, MaxBody: RootMaxBody, Codes: codes}
}

// PeopleRoute is PUT /_baori/v1/people/{digest}, the route of people-upload.json.
func PeopleRoute() Route {
	codes := uploadCodes()
	codes[http.StatusConflict] = []string{CodePeopleNotInPolicy}
	return Route{Pattern: PeoplePattern, Param: paramDigest, MaxBody: PeopleMaxBody, Codes: codes}
}

// RollbackRoute is PUT /_baori/v1/environments/{environment}/rollback, the route of rollback-request.json.
func RollbackRoute() Route {
	codes := bodyCodes()
	codes[http.StatusForbidden] = []string{CodeSignerNotTrusted, CodeRollbackNotPerson}
	codes[http.StatusConflict] = slices.Concat([]string{
		CodeRollbackOldSequence, CodeRollbackStale, CodeRollbackPolicyChanged, CodeRollbackNotApproved,
	}, RollbackPinnedCodes())
	return Route{Pattern: RollbackPattern, Param: paramEnvironment, MaxBody: RollbackMaxBody, Codes: codes}
}

// ApprovedRoute is GET /_baori/v1/environments/{environment}/approved: the releases a rollback may go back to.
func ApprovedRoute() Route {
	return Route{Pattern: ApprovedPattern, Param: paramEnvironment, Codes: map[int][]string{
		http.StatusForbidden: {CodeSignerNotTrusted}, http.StatusTooManyRequests: {CodeTooManyUploads},
	}}
}

// FixItRoute is GET /_baori/v1/environments/{environment}/fix-it: the failed-try count alone.
func FixItRoute() Route {
	return Route{Pattern: FixItPattern, Param: paramEnvironment, Codes: map[int][]string{
		http.StatusTooManyRequests: {CodeTooManyUploads},
	}}
}

// GoLiveRoute is POST /_baori/v1/go-live/{release_digest}: the passkey confirmation of a production release.
func GoLiveRoute() Route {
	return Route{
		Pattern: GoLivePattern, Param: "release_digest", MaxBody: PageMaxBody,
		Codes: pageCodes(CodeGoLiveNotWaiting),
	}
}

// WideningRoute is POST /_baori/v1/widening/{digest}: the passkey confirmation of a widening policy change.
func WideningRoute() Route {
	return Route{
		Pattern: WideningPattern, Param: paramDigest, MaxBody: PageMaxBody,
		Codes: pageCodes(CodeWideningNotWaiting),
	}
}

// PasskeyEnrolRoute is POST /_baori/v1/passkeys/new: a passkey added with a single-use enrol code.
func PasskeyEnrolRoute() Route {
	return Route{Pattern: PasskeyEnrolPattern, MaxBody: PageMaxBody, Codes: map[int][]string{
		http.StatusBadRequest:            {CodePasskeyRefused},
		http.StatusForbidden:             {CodePasskeyEnrolCode},
		http.StatusRequestEntityTooLarge: {CodeBodyTooLarge},
		http.StatusTooManyRequests:       {CodeTooManyUploads},
	}}
}

// ChallengeRoute is POST /_baori/v1/passkeys/challenge: a fresh challenge for one purpose and binding. An enrol
// challenge takes an enrol code and is refused as PasskeyEnrolRoute refuses it. The 409 of a person who has a passkey
// is not listed: its code is no route code, so the handler writes it.
func ChallengeRoute() Route {
	return Route{Pattern: ChallengePattern, MaxBody: PageMaxBody, Codes: map[int][]string{
		http.StatusBadRequest:            {CodeWrongMediaType, CodePasskeyRefused},
		http.StatusForbidden:             {CodePasskeyEnrolCode},
		http.StatusRequestEntityTooLarge: {CodeBodyTooLarge},
		http.StatusTooManyRequests:       {CodeTooManyUploads},
	}}
}

// ViewRoute is POST /_baori/v1/view, the route of view-link.json: the link in the Baori-View-Link header with a
// passkey assertion.
func ViewRoute() Route {
	return Route{Pattern: ViewPattern, MaxBody: PageMaxBody, Codes: map[int][]string{
		http.StatusBadRequest:            {CodeViewLinkInQuery, CodeViewLinkBad, CodeViewLinkPurposeRetired},
		http.StatusForbidden:             {CodeViewPersonNotInPolicy, CodePasskeyRefused, CodePasskeyNotRegistered},
		http.StatusConflict:              {CodePasskeyChallengeSpent},
		http.StatusGone:                  {CodeViewLinkUsed, CodeViewLinkExpired},
		http.StatusRequestEntityTooLarge: {CodeBodyTooLarge},
		http.StatusTooManyRequests:       {CodeTooManyUploads},
	}}
}

// pageCodes are the refusals of a page confirmed with the server passkey, with the code of a page nothing waits on.
func pageCodes(notWaiting string) map[int][]string {
	return map[int][]string{
		http.StatusBadRequest:            {CodeDigestMismatch, CodePasskeyRefused},
		http.StatusForbidden:             {CodePasskeyNotRegistered},
		http.StatusConflict:              {notWaiting, CodePasskeyChallengeSpent},
		http.StatusRequestEntityTooLarge: {CodeBodyTooLarge},
		http.StatusTooManyRequests:       {CodeTooManyUploads},
	}
}

// bodyCodes are the refusals of a body whose path names an environment rather than a digest.
func bodyCodes() map[int][]string {
	return map[int][]string{
		http.StatusBadRequest:            {CodeBadBundle, CodeWrongMediaType},
		http.StatusRequestEntityTooLarge: {CodeBodyTooLarge},
		http.StatusTooManyRequests:       {CodeTooManyUploads},
	}
}

func uploadCodes() map[int][]string {
	return map[int][]string{
		http.StatusBadRequest:            {CodeDigestMismatch, CodeBadBundle, CodeWrongMediaType},
		http.StatusForbidden:             {CodeSignerNotTrusted},
		http.StatusRequestEntityTooLarge: {CodeBodyTooLarge},
		http.StatusTooManyRequests:       {CodeTooManyUploads},
	}
}

// Digest reads the route's path digest and reports whether it is sha256 and 64 lowercase hex digits; a handler
// answers digest-mismatch before any storage lookup when it is not.
func (r Route) Digest(request *http.Request) (string, bool) {
	digest := request.PathValue(r.Param)
	return digest, digestPattern.MatchString(digest)
}

// Environment reads the route's path environment and reports whether it is an environment name; a handler refuses
// before any lookup when it is not.
func (r Route) Environment(request *http.Request) (string, bool) {
	environment := request.PathValue(r.Param)
	return environment, environmentPattern.MatchString(environment)
}

// Refused is one refusal a route answers: the HTTP status, the route code and, on a chain refusal, the C10 code.
type Refused struct {
	Status    int
	Code      string
	ChainCode string
	// Sentence, when set, is said in place of the code's own: one that names what this refusal is about.
	Sentence string
	// WaitingRuns is how many runs that are not finished hold the operation back, and Oldest when the first started.
	WaitingRuns int64
	Oldest      string
}

// Refuse gives the refusal a route answers for a code: a route code with the status its schema lists it under, a C10
// chain code as 409 chain-refused carrying it, and any other server code, such as state-not-writable, as 500.
func (r Route) Refuse(code string) Refused {
	for status, codes := range r.Codes {
		for _, known := range codes {
			if known == code {
				return Refused{Status: status, Code: code}
			}
		}
	}
	if IsChainCode(code) {
		if _, ok := r.Codes[http.StatusConflict]; ok {
			return Refused{Status: http.StatusConflict, Code: CodeChainRefused, ChainCode: code}
		}
	}
	return Refused{Status: http.StatusInternalServerError, Code: code}
}
