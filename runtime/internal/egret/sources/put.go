package sources

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// The request parts the route reads before the body: the bundle header and the one media type it takes.
const (
	BundleHeader = "Baori-Release-Bundle"
	mediaType    = "application/zstd"
	maxBundleB64 = 1400000
)

// The route codes this handler answers itself; the others come from chain.
const (
	codeBadBundle      = "bad-bundle"
	codeDigestMismatch = "digest-mismatch"
	codeNotTrusted     = "signer-not-trusted"
	codeWrongMedia     = "wrong-media-type"
)

// Handler is PUT /_baori/v1/sources/{source_digest}. It parses the request, asks chain what it needs and answers the
// named code. Mount it as chain.Limit(route, limiter, chain.BodyLimit(route, handler)) on chain.SourcePattern.
type Handler struct {
	Policies chain.PolicyStore
	Sources  chain.SourceStore
}

// ServeHTTP checks everything before it reads the body, in this order: the path digest, the bundle header, the media
// type, the release bundle's signature under the current trust policy, the digest and size the release names, and the
// body limit. Then it answers 200 for a stored digest, or streams the body into the store and answers 201.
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
	if code := h.admit(raw, digest, r.ContentLength); code != "" {
		chain.WriteRefusal(w, route.Refuse(code))
		return
	}
	if h.Sources.Has(digest) {
		w.WriteHeader(http.StatusOK)
		return
	}
	if err := h.Sources.Put(r.Context(), digest, raw, r.Body); err != nil {
		h.fail(w, r, route, err)
		return
	}
	w.WriteHeader(http.StatusCreated)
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

// bundleOf reads the Baori-Release-Bundle header: base64url without padding, at most 1.4 MB.
func bundleOf(r *http.Request) ([]byte, bool) {
	header := r.Header.Get(BundleHeader)
	if header == "" || len(header) > maxBundleB64 {
		return nil, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(header)
	return raw, err == nil
}

// admit answers the refusal code for a bundle, or "" when the bundle is signed by a key of the current trust policy
// and names this digest. An unreadable or tampered bundle is bad-bundle; a signer the policy does not list, or no
// policy yet, is signer-not-trusted.
func (h Handler) admit(raw []byte, digest string, length int64) string {
	payload, code := h.verified(raw)
	if code != "" {
		return code
	}
	var release contract.Release
	if err := json.Unmarshal(payload, &release); err != nil || release.SourceBuild == nil {
		return codeBadBundle
	}
	build := release.SourceBuild
	if string(build.Digest) != digest {
		return codeDigestMismatch
	}
	if build.SizeBytes != nil && (*build.SizeBytes > chain.SourceMaxBody || length > *build.SizeBytes) {
		return chain.CodeBodyTooLarge
	}
	if length > chain.SourceMaxBody {
		return chain.CodeBodyTooLarge
	}
	return ""
}

func (h Handler) verified(raw []byte) ([]byte, string) {
	current, found, err := h.Policies.Current()
	if err != nil {
		return nil, chain.CodeStateNotWritable
	}
	if !found {
		return nil, codeNotTrusted
	}
	var policy contract.TrustPolicy
	if err := json.Unmarshal(current.Payload, &policy); err != nil {
		return nil, chain.CodeStateNotWritable
	}
	for _, scope := range []string{chain.ScopeStrict, chain.ScopeTest} {
		payload, code := verifyUnder(raw, policy, scope)
		if code != "wrong-key" {
			return payload, code
		}
	}
	return nil, codeNotTrusted
}

// verifyUnder verifies the bundle under the policy keys of one scope. A bundle no key of the scope signed answers
// wrong-key so the caller tries the next scope; any other failure is bad-bundle.
func verifyUnder(raw []byte, policy contract.TrustPolicy, scope string) ([]byte, string) {
	keys, err := chain.KeySetOf(policy, scope)
	if err != nil {
		return nil, chain.CodeStateNotWritable
	}
	payload, _, err := dsse.VerifyBundle(raw, keys, string(dsse.PayloadTypeRelease))
	if err == nil {
		return payload, ""
	}
	var refusal *dsse.Refusal
	if errors.As(err, &refusal) && refusal.Code == dsse.CodeWrongKey {
		return nil, "wrong-key"
	}
	return nil, codeBadBundle
}
