// Package erase is the server half of an erase (I21, I32, FR-46): the runtime road route that takes a signed erase
// request (erase-request.json, dsse.PayloadTypeEraseRequest) from a key in the current trust policy, refuses an
// unsigned, wrongly signed, stale or replayed one with a stable code, erases the case or subject from every part,
// writes an erase-request audit event and answers the erase receipt (erase-receipt.json). The same request sent again
// is safe: it erases nothing more and answers the same receipt.
//
// A test key may erase on a test environment; production needs a presence key.
package erase

import (
	"encoding/json"
	"net/http"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// Pattern is the erase route. The signed request names its scope, case or subject.
const Pattern = "POST /_baori/v1/environments/{environment}/erase"

// ScopedPattern is the erase route with the scope in the path as well; the path scope must equal the request's.
const ScopedPattern = Pattern + "/{scope}"

// Patterns are both erase routes, for a server to mount the one handler on.
func Patterns() []string { return []string{Pattern, ScopedPattern} }

// MaxBody is the body limit of an erase request bundle: 64 KiB.
const MaxBody int64 = 64 << 10

// The scopes an erase covers, as the receipt names them.
const (
	ScopeCase    = "case"
	ScopeSubject = "subject"
)

// The codes the erase route refuses with. Each one is stable and has a sentence that says the next step.
const (
	CodeUnsigned   = "erase-unsigned"
	CodeNotAllowed = "erase-not-allowed"
	CodeExpired    = "erase-expired"
	CodeReplay     = "erase-replay"
	CodeBadScope   = "erase-bad-scope"
	CodeNotReady   = "erase-not-ready"
)

// Codes are the erase route's own codes, in a fixed order, for a client table to mirror.
func Codes() []string {
	return []string{CodeUnsigned, CodeNotAllowed, CodeExpired, CodeReplay, CodeBadScope, CodeNotReady}
}

// Route is the erase route as the chain's limiter and body limit read it.
func Route() chain.Route {
	return chain.Route{Pattern: Pattern, Param: "environment", MaxBody: MaxBody, Codes: map[int][]string{
		http.StatusBadRequest:            {chain.CodeBadBundle, chain.CodeWrongMediaType, CodeBadScope},
		http.StatusForbidden:             {CodeUnsigned, CodeNotAllowed},
		http.StatusConflict:              {CodeExpired, CodeReplay},
		http.StatusRequestEntityTooLarge: {chain.CodeBodyTooLarge},
		http.StatusTooManyRequests:       {chain.CodeTooManyUploads},
		http.StatusServiceUnavailable:    {CodeNotReady},
	}}
}

// sentences say the next step for each erase code.
func sentences() map[string]string {
	return map[string]string{
		CodeUnsigned: "The erase request is not signed, or its signature does not hold. Sign it with a key in the " +
			"current trust policy and send it again.",
		CodeNotAllowed: "No key allowed to erase here signed the request. A test key may erase only a test " +
			"environment; production needs a presence key. Sign with one and send it again.",
		CodeExpired: "The erase request is too old or dated in the future. Make a new request and send it within " +
			"five minutes.",
		CodeReplay: "The erase request reuses a nonce another request already used. Make a new request with a " +
			"fresh nonce.",
		CodeBadScope: "An erase covers a case or a subject, and the path scope must match the scope the signed " +
			"request names. Send it to .../erase, or to .../erase/case or .../erase/subject as the request says.",
		CodeNotReady: "This server has no erase salt set, or cannot keep its erase records, so it erased nothing. " +
			"Ask the operator to set the salt and check the state volume, then send the request again.",
	}
}

// Sentence is the one sentence that says the next step for an erase code; any other code takes the chain's sentence.
func Sentence(code string) string {
	if sentence, ok := sentences()[code]; ok {
		return sentence
	}
	return chain.Sentence(code)
}

// refusal is the body of every erase refusal: the code and the sentence. It never echoes the request.
type refusal struct {
	Code     string `json:"code"`
	Sentence string `json:"sentence"`
}

// writeRefusal answers a refusal with the status the route lists the code under.
func writeRefusal(w http.ResponseWriter, code string) {
	refused := Route().Refuse(code)
	writeJSON(w, refused.Status, refusal{Code: refused.Code, Sentence: Sentence(refused.Code)})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
