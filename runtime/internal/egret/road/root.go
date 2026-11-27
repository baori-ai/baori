package road

import (
	"encoding/json"
	"net/http"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse/keyless"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/gate"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// rootType is the media type of a Sigstore trusted root, the body of the trusted-root route.
const rootType = "application/vnd.dev.sigstore.trustedroot+json;version=0.1"

// Roots is where the trusted root in force lives: *apply.Pipeline keeps it in the connector state.
type Roots interface {
	CurrentRoot() *keyless.TrustedRoot
	InstallRoot(raw []byte) error
}

// RootOptions is what the trusted-root route needs: the policy store whose digest each reply names, the roots, the
// shipped root an offer must chain to (nil reads keyless.Shipped), the clock and the per-caller limiter.
type RootOptions struct {
	Policies chain.PolicyStore
	Roots    Roots
	Shipped  *keyless.TrustedRoot
	Now      seams.Now
	Limiter  *chain.Limiter
}

type rootHandler struct {
	base
	o RootOptions
}

// NewTrustedRootHandler is the trusted-root route (FR-25), behind its limiter and 1 MiB body limit. Mount it on
// chain.TrustedRootPattern.
func NewTrustedRootHandler(o RootOptions) http.Handler {
	if o.Shipped == nil {
		o.Shipped, _ = keyless.Shipped()
	}
	h := rootHandler{base: base{policies: o.Policies, now: o.Now}, o: o}
	return mounted(chain.TrustedRootRoute(), o.Limiter, o.Now, h)
}

// ServeHTTP checks, in this order: the path digest, the media type, the exact bytes against the path digest, that the
// bytes read as a trusted root (bad-bundle), that its certificate authorities chain to a root certificate of
// Sigstore's own root this build ships (root-not-chained), that it has not expired (root-expired), and that its serial
// is strictly above the root in force (root-lower-serial). The same root again answers 200. An accepted root is kept
// in the connector state and used by the next keyless check, and answers 201.
func (h rootHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	route := chain.TrustedRootRoute()
	digest, ok := route.Digest(r)
	if !ok {
		h.refuse(w, route, chain.CodeDigestMismatch)
		return
	}
	if !mediaIs(r.Header.Get("Content-Type"), rootType) {
		h.refuse(w, route, chain.CodeWrongMediaType)
		return
	}
	raw, code := readBody(r)
	if code != "" {
		h.refuse(w, route, code)
		return
	}
	if chain.DigestOf(raw) != digest {
		h.refuse(w, route, chain.CodeDigestMismatch)
		return
	}
	offered, err := keyless.LoadTrustedRoot(raw)
	if err != nil {
		h.refuse(w, route, chain.CodeBadBundle)
		return
	}
	current := h.o.Roots.CurrentRoot()
	if current != nil && current.Digest() == digest {
		h.answer(w, http.StatusOK, map[string]any{"serial": offered.Serial()})
		return
	}
	if code := h.check(raw, offered, current); code != "" {
		h.refuse(w, route, code)
		return
	}
	if err := h.o.Roots.InstallRoot(raw); err != nil {
		h.refuse(w, route, chain.CodeStateNotWritable)
		return
	}
	h.answer(w, http.StatusCreated, map[string]any{"serial": offered.Serial()})
}

// check gives the refusal for an offered root, or nothing when it may replace the root in force.
func (h rootHandler) check(raw []byte, offered, current *keyless.TrustedRoot) string {
	if h.o.Shipped == nil || !chained(raw, h.o.Shipped.Bytes()) {
		return chain.CodeRootNotChained
	}
	if offered.Expired(h.now()) {
		return chain.CodeRootExpired
	}
	if current != nil && offered.Serial() <= current.Serial() {
		return chain.CodeRootLowerSerial
	}
	return ""
}

// rootCerts is the part of a trusted root file the chain check reads: each certificate authority's chain.
type rootCerts struct {
	Sigstore struct {
		Authorities []struct {
			Chain struct {
				Certificates []struct {
					RawBytes string `json:"rawBytes"`
				} `json:"certificates"`
			} `json:"certChain"`
		} `json:"certificateAuthorities"`
	} `json:"sigstore_trusted_root"`
}

// chained reports whether every certificate authority of an offered root ends in a root certificate that Sigstore's
// own root, as this build ships it, also names: a root that adds an authority Sigstore does not vouch for is not
// chained.
func chained(offered, shipped []byte) bool {
	anchors := anchorsOf(shipped)
	ends := anchorsOf(offered)
	if len(anchors) == 0 || len(ends) == 0 {
		return false
	}
	for _, end := range ends {
		if !slices.Contains(anchors, end) {
			return false
		}
	}
	return true
}

// anchorsOf lists the last certificate of each authority's chain, its root.
func anchorsOf(raw []byte) []string {
	var file rootCerts
	if json.Unmarshal(raw, &file) != nil {
		return nil
	}
	var anchors []string
	for _, authority := range file.Sigstore.Authorities {
		certs := authority.Chain.Certificates
		if len(certs) == 0 || certs[len(certs)-1].RawBytes == "" {
			return nil
		}
		anchors = append(anchors, certs[len(certs)-1].RawBytes)
	}
	return anchors
}

// Keyless is the keyless verifier factory the gate binds (gate.Options.Keyless): each check runs against the root in
// force at that moment, so a root the road accepted is used by the next check with no restart.
func Keyless(roots Roots, clock func() time.Time) func(keyless.Identity) gate.Keyless {
	return func(identity keyless.Identity) gate.Keyless {
		return gate.KeylessUnder(roots.CurrentRoot(), clock)(identity)
	}
}
