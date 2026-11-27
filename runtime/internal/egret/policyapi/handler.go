package policyapi

import (
	"context"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	roadseams "github.com/baori-ai/baori/runtime/internal/egret/seams"
	"github.com/baori-ai/baori/runtime/internal/egret/widening"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
)

// Accept is the C10 chain verifier's check of a next policy against the current one at a time: nil when the next
// continues the chain, or chain.Refuse with the named C10 code. Its signers are the key ids that verified under the
// current policy.
type Accept func(current, next chain.Signed, now time.Time) error

// Options are what the policy route needs: the policy history on the server's state volume, the chain verifier, the
// clock it checks expiry by, the audit log (nil writes no audit record), the limiter of uploads per signer, taken
// once the signatures verified (nil takes the route default of 6 a minute per signing key), and the widenings held
// for the widening page with the people documents they are read against (nil Widenings puts every accepted policy in
// force at once). Appended, when set, is told of every policy appended once it is in force: the connector starts the
// team-of-two pause and writes the guard's policy feed from it. First and FirstDigest enrol the first policy on a
// server with none: FirstDigest is BAORI_TRUST_POLICY_DIGEST, empty refuses every first upload.
type Options struct {
	Store       chain.PolicyStore
	Accept      Accept
	Clock       seams.Clock
	Audit       *chain.AuditLog
	Signers     *chain.Limiter
	Widenings   roadseams.PendingWidenings
	People      roadseams.PeopleStore
	Appended    func(next chain.Signed)
	First       First
	FirstDigest string
}

// handler answers PUT /_baori/v1/policies/{digest}. One upload at a time checks and appends, and the store's Append
// refuses a policy that does not follow the one in force, so two uploads, or an upload and a confirmed widening,
// never both continue the same policy.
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
	route := chain.PolicyUploadRoute()
	return chain.Limit(route, limiter, chain.BodyLimit(route, NewHandler(opts)))
}

// ServeHTTP checks the media type, the path digest, the bundle and its payload digest, answers 200 for a policy
// already accepted, verifies the signers under the current policy, runs the chain check, and only then appends: 201.
// Nothing is stored before every check passed.
func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	route := chain.PolicyUploadRoute()
	digest, status, code := h.put(r, route)
	if code != "" {
		h.record(chain.AuditRecord{Event: chain.EventPolicyRefused, Code: code, Digest: digest})
		chain.WriteRefusal(w, route.Refuse(code))
		return
	}
	if status == http.StatusAccepted {
		w.Header().Set("Location", WideningPage(digest))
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
	status, err := h.store(r.Context(), chain.Signed{Digest: digest, Payload: payload, Bundle: bundle})
	if err != nil {
		return digest, 0, codeOf(err)
	}
	return digest, status, ""
}

func (h *handler) store(ctx context.Context, next chain.Signed) (int, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, found, err := h.opts.Store.Accepted(next.Digest); err != nil || found {
		return http.StatusOK, err
	}
	if status, done, err := h.first(next); done {
		return status, err
	}
	current, next, err := h.continuing(next)
	if err != nil {
		return 0, err
	}
	if !h.takeSigners(next.Signers) {
		return 0, chain.Refuse(chain.CodeTooManyUploads)
	}
	if err := h.opts.Accept(current, next, h.opts.Clock.Now()); err != nil {
		return 0, err
	}
	if held, err := h.hold(ctx, current, next); err != nil || held {
		return http.StatusAccepted, err
	}
	if err := h.opts.Store.Append(next); err != nil {
		return 0, err
	}
	h.record(chain.AuditRecord{Event: chain.EventPolicyAccepted, KeyID: next.Signers[0], Digest: next.Digest})
	h.appended(next)
	return http.StatusCreated, nil
}

// continuing reads the policy in force and checks the next one continues it (verify): a server with no policy is
// signer-not-trusted.
func (h *handler) continuing(next chain.Signed) (chain.Signed, chain.Signed, error) {
	current, found, err := h.opts.Store.Current()
	if err != nil {
		return chain.Signed{}, next, err
	}
	if !found {
		return chain.Signed{}, next, chain.Refuse(CodeSignerNotTrusted)
	}
	next, err = h.verify(current, next)
	return current, next, err
}

// WideningPage is the path of the page a held widening is confirmed on.
func WideningPage(digest string) string {
	return "/_baori/v1/widening/" + digest
}

// hold keeps a policy that widens what releases reach (AF-D118) in the pending widenings instead of putting it in
// force, replacing any widening waiting before it, and reports whether it did. The policy in force stays until a person
// confirms the change on the widening page. A server with no pending widenings holds nothing.
func (h *handler) hold(ctx context.Context, current, next chain.Signed) (bool, error) {
	if h.opts.Widenings == nil {
		return false, nil
	}
	before, err := policyOf(current.Payload)
	if err != nil {
		return false, err
	}
	after, err := policyOf(next.Payload)
	if err != nil {
		return false, err
	}
	change, widens, err := widening.Of(ctx, before, after, h.opts.People)
	if err != nil || !widens {
		return false, err
	}
	change.Digest, change.PreviousDigest, change.Signed = next.Digest, current.Digest, next
	change.StoredAt = h.opts.Clock.Now()
	if err := h.opts.Widenings.Hold(ctx, change); err != nil {
		return false, err
	}
	h.record(chain.AuditRecord{
		Event: chain.EventPolicyAccepted, KeyID: next.Signers[0], Digest: next.Digest,
		Code: "widening-held",
	})
	return true, nil
}

// Apply is what the widening page puts a confirmed widening in force with: the policy route's checks against the
// policy in force at that moment (the signers, the shape, the next sequence and the chain verifier), then the append.
// A widening the policy in force has moved past is refused with the chain code, and one already in force is nil.
func Apply(opts Options) widening.Apply {
	h := NewHandler(opts).(*handler)
	return func(_ context.Context, next chain.Signed) error {
		h.mu.Lock()
		defer h.mu.Unlock()
		if _, found, err := h.opts.Store.Accepted(next.Digest); err != nil || found {
			return err
		}
		current, next, err := h.continuing(next)
		if err != nil {
			return err
		}
		if err := h.opts.Accept(current, next, h.opts.Clock.Now()); err != nil {
			return err
		}
		if err := h.opts.Store.Append(next); err != nil {
			return err
		}
		h.record(chain.AuditRecord{Event: chain.EventPolicyAccepted, KeyID: next.Signers[0], Digest: next.Digest})
		h.appended(next)
		return nil
	}
}

// appended tells the Appended hook of a policy now in force.
func (h *handler) appended(next chain.Signed) {
	if h.opts.Appended != nil {
		h.opts.Appended(next)
	}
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
