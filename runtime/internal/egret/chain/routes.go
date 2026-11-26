package chain

import (
	"net/http"
	"regexp"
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

// The upload limits per route: at most 6 uploads a minute per caller and 2 in flight per server.
const (
	UploadsPerMinute = 6
	UploadsInFlight  = 2
)

// digestPattern is the path digest a route checks before any storage lookup.
var digestPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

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
	return Route{Pattern: PolicyPattern, Param: "digest", MaxBody: PolicyMaxBody, Codes: codes}
}

// SourceRoute is PUT /_baori/v1/sources/{source_digest}, the route of source-upload.json.
func SourceRoute() Route {
	return Route{Pattern: SourcePattern, Param: "source_digest", MaxBody: SourceMaxBody, Codes: uploadCodes()}
}

func uploadCodes() map[int][]string {
	return map[int][]string{
		http.StatusBadRequest:            {"digest-mismatch", "bad-bundle", "wrong-media-type"},
		http.StatusForbidden:             {"signer-not-trusted"},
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

// Refused is one refusal a route answers: the HTTP status, the route code and, on a chain refusal, the C10 code.
type Refused struct {
	Status    int
	Code      string
	ChainCode string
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
