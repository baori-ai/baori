package policyapi

import (
	"io"
	"log/slog"
	"mime"
	"net/http"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
)

// Accept is the C10 chain verifier's check of a next policy against the current one at a time: nil when the next
// continues the chain, or chain.Refuse with the named C10 code. Its signers are the key ids that verified under the
// current policy.
type Accept func(current, next chain.Signed, now time.Time) error

// Options are what the policy route needs: the policy history on the server's state volume, the chain verifier, the
// clock it checks expiry by, the audit log (nil writes no audit record) and the limiter of uploads per signer, taken
// once the signatures verified (nil takes the route default of 6 a minute per signing key).
type Options struct {
	Store   chain.PolicyStore
	Accept  Accept
	Clock   seams.Clock
	Audit   *chain.AuditLog
	Signers *chain.Limiter
}

// handler answers PUT /_baori/v1/policies/{digest}. One upload at a time checks and appends, so two uploads never
// both continue the same policy.
type handler struct {
	opts    Options
	checker func() (*contract.Checker, error)
	mu      sync.Mutex
}

// NewHandler is the bare handler of PUT /_baori/v1/policies/{digest}; Route puts the body limit and the rate limit in
// front of it.
func NewHandler(opts Options) http.Handler {
	if opts.Signers == nil {
		opts.Signers = chain.NewLimiter(opts.Clock)
	}
	return &handler{opts: opts, checker: sync.OnceValues(newChecker)}
}

// Route is the policy route as the connector serves it: at most 6 uploads a minute per caller and 2 in flight, a body
// over 256 KiB refused before it is read, then the handler.
func Route(opts Options, limiter *chain.Limiter) http.Handler {
	route := chain.PolicyRoute()
	return chain.Limit(route, limiter, chain.BodyLimit(route, NewHandler(opts)))
}

// ServeHTTP checks the media type, the path digest, the bundle and its payload digest, answers 200 for a policy
// already accepted, verifies the signers under the current policy, runs the chain check, and only then appends: 201.
// Nothing is stored before every check passed.
func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	route := chain.PolicyRoute()
	digest, status, code := h.put(r, route)
	if code != "" {
		h.record(chain.AuditRecord{Event: chain.EventPolicyRefused, Code: code, Digest: digest})
		chain.WriteRefusal(w, route.Refuse(code))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
}

func (h *handler) put(r *http.Request, route chain.Route) (string, int, string) {
	if !isBundleType(r.Header.Get("Content-Type")) {
		return "", 0, CodeWrongMediaType
	}
	digest, ok := route.Digest(r)
	if !ok {
		return "", 0, CodeDigestMismatch
	}
	bundle, err := io.ReadAll(r.Body)
	if err != nil {
		return digest, 0, bodyCode(err)
	}
	payload, err := payloadOf(bundle)
	if err != nil {
		return digest, 0, CodeBadBundle
	}
	if chain.DigestOf(payload) != digest {
		return digest, 0, CodeDigestMismatch
	}
	status, err := h.store(chain.Signed{Digest: digest, Payload: payload, Bundle: bundle})
	if err != nil {
		return digest, 0, codeOf(err)
	}
	return digest, status, ""
}

func (h *handler) store(next chain.Signed) (int, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, found, err := h.opts.Store.Accepted(next.Digest); err != nil || found {
		return http.StatusOK, err
	}
	current, found, err := h.opts.Store.Current()
	if err != nil {
		return 0, err
	}
	if !found {
		return 0, chain.Refuse(CodeSignerNotTrusted)
	}
	if next, err = h.verify(current, next); err != nil {
		return 0, err
	}
	if !h.takeSigners(next.Signers) {
		return 0, chain.Refuse(chain.CodeTooManyUploads)
	}
	if err := h.opts.Accept(current, next, h.opts.Clock.Now()); err != nil {
		return 0, err
	}
	if err := h.opts.Store.Append(next); err != nil {
		return 0, err
	}
	h.record(chain.AuditRecord{Event: chain.EventPolicyAccepted, KeyID: next.Signers[0], Digest: next.Digest})
	return http.StatusCreated, nil
}

// verify finds the signers of the next policy under the current policy's keys, then checks the next policy's shape
// and that its sequence is one more than the current one, so the chain never forks and never rolls back whatever the
// chain verifier says: the signatures are checked before anything in the payload is read.
func (h *handler) verify(current, next chain.Signed) (chain.Signed, error) {
	policy, err := policyOf(current.Payload)
	if err != nil {
		return next, chain.Refuse(chain.CodeStateNotWritable)
	}
	if next.Signers, err = signersUnder(policy, next.Bundle); err != nil {
		return next, err
	}
	checker, err := h.checker()
	if err != nil {
		return next, err
	}
	offered, err := readPolicy(checker, next.Payload)
	if err != nil {
		return next, err
	}
	if offered.Sequence != policy.Sequence+1 {
		return next, chain.Refuse(codeSequenceSkipped)
	}
	return next, nil
}

// takeSigners counts one upload against each key that signed it, after its signature verified, so one signer who
// sends too many policies is refused with too-many-uploads whatever address the uploads come from, and a stranger
// with no trusted key never uses up a signer's allowance.
func (h *handler) takeSigners(signers []string) bool {
	for _, signer := range signers {
		done, ok := h.opts.Signers.Take("signer " + signer)
		if !ok {
			return false
		}
		done()
	}
	return true
}

func (h *handler) record(record chain.AuditRecord) {
	if h.opts.Audit == nil {
		return
	}
	record.At = h.opts.Clock.Now()
	if err := h.opts.Audit.Record(record); err != nil {
		slog.Warn("the policy route could not write its audit record; check the state volume", "event",
			record.Event, "error", err)
	}
}

func isBundleType(header string) bool {
	media, _, err := mime.ParseMediaType(header)
	return err == nil && media == dsse.BundleMediaType
}

func bodyCode(err error) string {
	if chain.IsTooLarge(err) {
		return chain.CodeBodyTooLarge
	}
	return CodeBadBundle
}
