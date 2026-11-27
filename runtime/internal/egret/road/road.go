// Package road serves the runtime road (I26, FR-24 to FR-27): the routes the person's laptop sends a signed desired
// state, a Sigstore trusted root, a people document and a rollback request to, on the server's own HTTPS address and
// never through Egret. Every route checks the signature against the current trust policy before anything is stored,
// answers a refusal with its named code and one sentence, and carries the baori-policy-digest header naming the policy
// this server holds, so the laptop can tell it talks to the server it recorded.
//
// Each constructor returns an http.Handler already behind the route's per-caller limiter and body limit; the connector
// mounts it on its chain pattern.
package road

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// PolicyDigestHeader is the header every road reply names the digest of the policy this server holds in; it is absent
// while the server holds none.
const PolicyDigestHeader = "Baori-Policy-Digest"

// bundleType is the media type of a Sigstore bundle v0.3, the body of the people and rollback routes.
const bundleType = dsse.BundleMediaType

// keyEnvironment and keyRelease are the answer fields naming the environment and the release.
const (
	keyEnvironment = "environment"
	keyRelease     = "release_digest"
)

// sentenced is a refusal that carries its own sentence, such as the plan limit with the plan's number.
type sentenced interface {
	Sentence() string
}

// base is what every road handler shares: the policy store whose current digest each reply names and the clock.
type base struct {
	policies chain.PolicyStore
	now      seams.Now
}

// digest is the digest of the policy in force, or nothing when none is held or it cannot be read.
func (b base) digest() string {
	if b.policies == nil {
		return ""
	}
	current, found, err := b.policies.Current()
	if err != nil || !found {
		return ""
	}
	return current.Digest
}

// header names the policy in force on the reply.
func (b base) header(w http.ResponseWriter) {
	if digest := b.digest(); digest != "" {
		w.Header().Set(PolicyDigestHeader, digest)
	}
}

// refuse answers a route refusal for a code with the policy header.
func (b base) refuse(w http.ResponseWriter, route chain.Route, code string) {
	b.header(w)
	chain.WriteRefusal(w, route.Refuse(code))
}

// refuseErr answers the refusal an error names: a sentenced refusal with its own sentence, a named refusal by its
// code, and anything else as state-not-writable.
func (b base) refuseErr(w http.ResponseWriter, route chain.Route, err error) {
	var own sentenced
	var refusal egret.Refusal
	switch {
	case errors.As(err, &own) && errors.As(err, &refusal):
		b.header(w)
		refused := route.Refuse(refusal.Code)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(refused.Status)
		_ = json.NewEncoder(w).Encode(map[string]string{"code": refused.Code, "sentence": own.Sentence()})
	case errors.As(err, &refusal):
		b.refuse(w, route, refusal.Code)
	default:
		b.refuse(w, route, chain.CodeStateNotWritable)
	}
}

// answer writes a JSON answer with the policy header.
func (b base) answer(w http.ResponseWriter, status int, body any) {
	b.header(w)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// mounted puts a handler behind the route's per-caller limiter and body limit. A nil limiter is the route default.
func mounted(route chain.Route, limiter *chain.Limiter, now seams.Now, handler http.Handler) http.Handler {
	if limiter == nil {
		limiter = chain.NewLimiter(clock{now: now})
	}
	if route.MaxBody > 0 {
		handler = chain.BodyLimit(route, handler)
	}
	return chain.Limit(route, limiter, handler)
}

// clock is a seams.Now as the engine clock the limiter reads; it never sleeps.
type clock struct {
	now seams.Now
}

func (c clock) Now() time.Time { return c.now() }

func (clock) Sleep(context.Context, time.Duration) error { return nil }

// mediaIs reports whether a Content-Type header names a media type, ignoring parameters other than those the type
// itself names.
func mediaIs(header, want string) bool {
	media, _, err := mime.ParseMediaType(header)
	if err != nil {
		return false
	}
	wanted, _, _ := strings.Cut(want, ";")
	return strings.EqualFold(media, wanted)
}

// readBody reads the whole body the body limit let through; a body over the limit is body-too-large.
func readBody(r *http.Request) ([]byte, string) {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		if chain.IsTooLarge(err) {
			return nil, chain.CodeBodyTooLarge
		}
		return nil, chain.CodeBadBundle
	}
	return raw, ""
}

// signedPayload reads the payload of a Sigstore bundle of one payload type, before it is verified: a bundle that does
// not read or names another payload type is bad-bundle. The caller verifies the signature before trusting it.
func signedPayload(bundle []byte, pt dsse.PayloadType) ([]byte, bool) {
	envelope, err := dsse.EnvelopeOfBundle(bundle)
	if err != nil || envelope.PayloadType != string(pt) {
		return nil, false
	}
	return dsse.StrictBase64(envelope.Payload)
}

// bundleOf wraps a DSSE envelope as a Sigstore bundle v0.3, the shape the policy signers verify.
func bundleOf(envelope json.RawMessage) []byte {
	raw, _ := json.Marshal(struct {
		MediaType    string          `json:"mediaType"`
		DSSEEnvelope json.RawMessage `json:"dsseEnvelope"`
	}{MediaType: dsse.BundleMediaType, DSSEEnvelope: envelope})
	return raw
}

// checker is the writer contract checker the road validates bodies with, compiled once; checking takes a lock, as the
// compiler behind it is not safe for use by many requests at once.
var (
	checker = sync.OnceValues(func() (*contract.Checker, error) { //nolint:gochecknoglobals // compiled once
		return contract.New(contract.Writer)
	})
	checkerMu sync.Mutex //nolint:gochecknoglobals // guards checker
)

// shaped checks raw JSON against a contract (and, for a route document, one of its components).
func shaped(name, def string, raw []byte) bool {
	c, err := checker()
	if err != nil {
		return false
	}
	checkerMu.Lock()
	defer checkerMu.Unlock()
	return c.CheckBytes(name, def, raw) == nil
}

// strict decodes raw JSON into a value, refusing an unknown field.
func strict(raw []byte, into any) bool {
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.DisallowUnknownFields()
	return decoder.Decode(into) == nil
}
