package chain

import (
	"encoding/json"
	"errors"
	"net/http"
)

// refusalBody is the body of every /_baori/v1 refusal: the route code, the sentence that says the fix and, on a 409,
// the C10 chain code. It never echoes the request body.
type refusalBody struct {
	Code      string `json:"code"`
	Sentence  string `json:"sentence"`
	ChainCode string `json:"chain_code,omitempty"`
}

// WriteRefusal answers a refusal with its status and the JSON body {code, sentence, chain_code}. A chain refusal's
// sentence is the chain code's, so it names the fix.
func WriteRefusal(w http.ResponseWriter, refused Refused) {
	sentence := Sentence(refused.Code)
	if refused.ChainCode != "" {
		sentence = Sentence(refused.ChainCode)
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(refused.Status)
	_ = json.NewEncoder(w).Encode(refusalBody{Code: refused.Code, Sentence: sentence, ChainCode: refused.ChainCode})
}

// BodyLimit refuses a request whose Content-Length is over the route's limit with body-too-large before the handler
// reads anything, and caps the body it hands on at the limit, so a body with no length stops there too; the handler
// tells that case by IsTooLarge.
func BodyLimit(route Route, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength > route.MaxBody {
			WriteRefusal(w, route.Refuse(CodeBodyTooLarge))
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, route.MaxBody)
		next.ServeHTTP(w, r)
	})
}

// IsTooLarge reports whether a read stopped at the body limit BodyLimit set.
func IsTooLarge(err error) bool {
	var tooLarge *http.MaxBytesError
	return errors.As(err, &tooLarge)
}
