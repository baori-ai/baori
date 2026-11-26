package sources

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
)

// The request parts the route reads before the body: the bundle header and the one media type it takes.
const (
	BundleHeader = "Baori-Release-Bundle"
	mediaType    = "application/zstd"
)

// The limits the public server and this route share. MaxBundle is the largest release bundle the CLI writes;
// MaxHeaderBytes is the header cap the public server sets, the encoded bundle plus room for every other header, so a
// valid bundle always reaches this handler. ReadIdle is how long an upload body may send nothing before it is cut
// off, and an upload must finish within a minute plus its declared size at MinRate bytes a second.
const (
	MaxBundle      = 1 << 20
	MaxHeaderBytes = 2 << 20
	ReadIdle       = 30 * time.Second
	MinRate        = 128 << 10
)

// maxBundleB64 is the header length that carries MaxBundle bytes, dsse.HeaderLimit(MaxBundle): base64url without
// padding takes 8 bits in 6.
const maxBundleB64 = (MaxBundle*8 + 5) / 6

// The route codes this handler answers itself; the others come from chain.
const (
	codeBadBundle      = "bad-bundle"
	codeDigestMismatch = "digest-mismatch"
	codeNotTrusted     = "signer-not-trusted"
	codeWrongMedia     = "wrong-media-type"
)

// Handler is PUT /_baori/v1/sources/{source_digest}. It parses the request, asks chain what it needs and answers the
// named code. Mount it as chain.Limit(route, limiter, chain.BodyLimit(route, handler)) on chain.SourcePattern, built
// by NewHandler. Environment is the server's own environment: a key of test scope lets a source in only when the
// policy marks that environment test. Signers limits the uploads of one signer, counted once the bundle verified,
// on top of the per-address limit in front of the handler; a nil Signers leaves only the per-address limit.
type Handler struct {
	Policies    chain.PolicyStore
	Sources     chain.SourceStore
	Environment string
	Signers     *chain.Limiter
	Idle        time.Duration
}

// NewHandler is the source route of a server in environment, with a per-signer limit of chain.UploadsPerMinute.
func NewHandler(policies chain.PolicyStore, store chain.SourceStore, environment string, clock seams.Clock) Handler {
	signers := &chain.Limiter{PerMinute: chain.UploadsPerMinute, InFlight: chain.UploadsInFlight, Clock: clock}
	return Handler{Policies: policies, Sources: store, Environment: environment, Signers: signers}
}

// Roomy is a source store that reserves room on its disk for an upload before the body is read, and refuses one that
// would leave the state volume short. The reservation ends with the function it gives.
type Roomy interface {
	Reserve(size int64) (func(), error)
}

// admitted is what a verified bundle let in: the key that signed it and the most bytes the body may hold.
type admitted struct {
	signer string
	size   int64
}

// ServeHTTP checks everything before it reads the body, in this order: the path digest, the bundle header, the media
// type, the release bundle's signature under the current trust policy, the digest and size the release names, the
// signer's own upload limit and the room on the state volume. Then it answers 200 for a stored digest, or streams at
// most the declared size of the body into the store and answers 201.
func (h Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	route := chain.SourceRoute()
	digest, ok := route.Digest(r)
	if !ok {
		chain.WriteRefusal(w, route.Refuse(codeDigestMismatch))
		return
	}
	raw, ok := bundleOf(r)
	if !ok || !isZstd(r.Header.Get("Content-Type")) {
		code := codeBadBundle
		if ok {
			code = codeWrongMedia
		}
		chain.WriteRefusal(w, route.Refuse(code))
		return
	}
	in, code := h.admit(raw, digest, r.ContentLength)
	if code != "" {
		chain.WriteRefusal(w, route.Refuse(code))
		return
	}
	done, code := h.hold(in, digest)
	defer done()
	if code != "" {
		chain.WriteRefusal(w, route.Refuse(code))
		return
	}
	if h.Sources.Has(digest) {
		w.WriteHeader(http.StatusOK)
		return
	}
	if err := h.Sources.Put(r.Context(), digest, raw, h.bodyOf(w, r, in.size)); err != nil {
		h.fail(w, r, route, err)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

// hold takes the signer's upload slot and reserves room for the body; done ends both. A stored digest needs no room.
func (h Handler) hold(in admitted, digest string) (func(), string) {
	ended := []func(){}
	done := func() {
		for _, end := range ended {
			end()
		}
	}
	if h.Signers != nil {
		end, ok := h.Signers.Take(in.signer)
		if !ok {
			return done, chain.CodeTooManyUploads
		}
		ended = append(ended, end)
	}
	roomy, ok := h.Sources.(Roomy)
	if !ok || h.Sources.Has(digest) {
		return done, ""
	}
	end, err := roomy.Reserve(in.size)
	if err != nil {
		return done, chain.CodeStateNotWritable
	}
	return func() { done(); end() }, ""
}

func (h Handler) fail(w http.ResponseWriter, r *http.Request, route chain.Route, err error) {
	var refusal egret.Refusal
	switch {
	case chain.IsTooLarge(err):
		chain.WriteRefusal(w, route.Refuse(chain.CodeBodyTooLarge))
	case errors.As(err, &refusal):
		chain.WriteRefusal(w, route.Refuse(refusal.Code))
	case r.Context().Err() != nil:
		return
	default:
		var cut *BodyError
		code := chain.CodeStateNotWritable
		if errors.As(err, &cut) {
			code = codeDigestMismatch
		}
		chain.WriteRefusal(w, route.Refuse(code))
	}
}

func isZstd(header string) bool {
	media, _, _ := strings.Cut(header, ";")
	return strings.EqualFold(strings.TrimSpace(media), mediaType)
}

// bundleOf reads the Baori-Release-Bundle header: base64url without padding, at most MaxBundle bytes once decoded.
func bundleOf(r *http.Request) ([]byte, bool) {
	raw, err := dsse.BundleFromHeader(r.Header.Get(BundleHeader), maxBundleB64)
	return raw, err == nil
}

// admit answers the signer and the most the body may hold, or the refusal code for a bundle. An unreadable or
// tampered bundle is bad-bundle; a signer the policy does not list for this server, or no policy yet, is
// signer-not-trusted; a declared size over the route limit, or a Content-Length over the declared size, is
// body-too-large.
func (h Handler) admit(raw []byte, digest string, length int64) (admitted, string) {
	payload, signer, code := h.verified(raw)
	if code != "" {
		return admitted{}, code
	}
	var release contract.Release
	if err := json.Unmarshal(payload, &release); err != nil || release.SourceBuild == nil {
		return admitted{}, codeBadBundle
	}
	build := release.SourceBuild
	if string(build.Digest) != digest {
		return admitted{}, codeDigestMismatch
	}
	size := chain.SourceMaxBody
	if build.SizeBytes != nil {
		size = *build.SizeBytes
	}
	if size > chain.SourceMaxBody || size < 0 || length > size {
		return admitted{}, chain.CodeBodyTooLarge
	}
	return admitted{signer: signer, size: size}, ""
}

// verified verifies the bundle under the strict keys of the policy, and under its test keys too when the policy
// marks this server's environment test. It gives the payload and the first key that signed it.
func (h Handler) verified(raw []byte) ([]byte, string, string) {
	current, found, err := h.Policies.Current()
	if err != nil {
		return nil, "", chain.CodeStateNotWritable
	}
	if !found {
		return nil, "", codeNotTrusted
	}
	var policy contract.TrustPolicy
	if err := json.Unmarshal(current.Payload, &policy); err != nil {
		return nil, "", chain.CodeStateNotWritable
	}
	for _, scope := range h.scopes(policy) {
		payload, signer, code := verifyUnder(raw, policy, scope)
		if code != "wrong-key" {
			return payload, signer, code
		}
	}
	return nil, "", codeNotTrusted
}

// scopes are the key scopes that may let a source in on this server: strict always, test only on an environment the
// policy marks test.
func (h Handler) scopes(policy contract.TrustPolicy) []string {
	environment, ok := policy.Environments[h.Environment]
	if h.Environment != "" && ok && environment.Rules == chain.ScopeTest {
		return []string{chain.ScopeStrict, chain.ScopeTest}
	}
	return []string{chain.ScopeStrict}
}

// verifyUnder verifies the bundle under the policy keys of one scope. A bundle no key of the scope signed answers
// wrong-key so the caller tries the next scope; any other failure is bad-bundle.
func verifyUnder(raw []byte, policy contract.TrustPolicy, scope string) ([]byte, string, string) {
	keys, err := chain.KeySetOf(policy, scope)
	if err != nil {
		return nil, "", chain.CodeStateNotWritable
	}
	payload, signers, err := dsse.VerifyBundle(raw, keys, string(dsse.PayloadTypeRelease))
	if err == nil && len(signers) > 0 {
		return payload, signers[0], ""
	}
	var refusal *dsse.Refusal
	if errors.As(err, &refusal) && refusal.Code == dsse.CodeWrongKey {
		return nil, "", "wrong-key"
	}
	return nil, "", codeBadBundle
}
