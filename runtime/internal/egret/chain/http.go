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

// PolicyDigestHeader is the header every runtime road reply names the digest of the policy this server holds in, read
// when the reply's status is written, so a reply to the policy route names the policy it just put in force. It is
// absent while the server holds none.
const PolicyDigestHeader = "Baori-Policy-Digest"

// NamingPolicy puts the policy digest header on every reply of next.
func NamingPolicy(store PolicyStore, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(&naming{ResponseWriter: w, store: store}, r)
	})
}

// naming is a response writer that names the policy in force once, just before the status goes out.
type naming struct {
	http.ResponseWriter
	store PolicyStore
	done  bool
}

func (n *naming) WriteHeader(status int) {
	n.name()
	n.ResponseWriter.WriteHeader(status)
}

func (n *naming) Write(raw []byte) (int, error) {
	n.name()
	return n.ResponseWriter.Write(raw)
}

// Unwrap gives the writer underneath, so http.ResponseController reaches its deadlines.
func (n *naming) Unwrap() http.ResponseWriter { return n.ResponseWriter }

func (n *naming) name() {
	if n.done {
		return
	}
	n.done = true
	if current, found, err := n.store.Current(); err == nil && found {
		n.ResponseWriter.Header().Set(PolicyDigestHeader, current.Digest)
	}
}

// ServerHeader is the header every runtime road reply names this server's id in: the server fingerprint the connector
// prints, as 64 lowercase hex characters. baori policy:send records it and baori release puts it in the desired state.
const ServerHeader = "Baori-Server"

// NamingServer puts this server's id on every reply of next, set before next runs. A nil id, or an empty one while the
// server has made no key yet, names none.
func NamingServer(id func() string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id != nil {
			if server := id(); server != "" {
				w.Header().Set(ServerHeader, server)
			}
		}
		next.ServeHTTP(w, r)
	})
}
