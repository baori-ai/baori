package runlog

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// The audit events of the run-log read: a read answered, and a read refused with its code.
const (
	EventRead        = "run-log-read"
	EventReadRefused = "run-log-refused"
)

// policyDigestHeader names the policy in force on every reply, as the other road routes do.
const policyDigestHeader = "Baori-Policy-Digest"

// ReadOptions is what the run-log read route needs: the run log, the policy store whose policy in force decides who
// may read (the road's policy lookup), the environment this server serves (empty serves any the policy names), the
// used nonces, the audit log every read is written to, the clock and the per-caller limiter.
type ReadOptions struct {
	Store       *Store
	Policies    chain.PolicyStore
	Environment string
	Nonces      *Nonces
	Audit       *chain.AuditLog
	Now         func() time.Time
	Limiter     *chain.Limiter
}

type readHandler struct {
	o ReadOptions
}

// NewReadHandler is the signed run-log read (FR-23), behind its limiter and 64 KiB body limit. Mount it on
// chain.RunLogPattern.
func NewReadHandler(o ReadOptions) http.Handler {
	if o.Nonces == nil {
		o.Nonces = &Nonces{Now: o.Now}
	}
	route := chain.RunLogRoute()
	limiter := o.Limiter
	if limiter == nil {
		limiter = chain.NewLimiter(clock{now: o.Now})
	}
	return chain.Limit(route, limiter, chain.BodyLimit(route, readHandler{o: o}))
}

// ServeHTTP checks, in this order: the path environment, an unsigned body (run-log-unsigned), the media type, the
// bundle (bad-bundle), a signature by a key the policy in force allows to release to the environment
// (run-log-not-allowed; a signature that does not hold is run-log-unsigned), the read's shape (bad-bundle), its
// environment the path's (run-log-not-allowed), its time window (run-log-expired), its policy digest the one in force
// (run-log-not-allowed) and its nonce unused (run-log-replay). It answers the run-log contract. Every read is audited.
func (h readHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	route := chain.RunLogRoute()
	environment, ok := route.Environment(r)
	if !ok || (h.o.Environment != "" && environment != h.o.Environment) {
		h.refuse(w, route, chain.CodeRunLogNotAllowed, "", nil)
		return
	}
	read, policyDigest, code := h.signed(r, environment)
	if code != "" {
		h.refuse(w, route, code, policyDigest, read.keyIDs)
		return
	}
	query := Query{Environment: environment, Limit: int(read.request.Limit)}
	if read.request.RunID != nil {
		query.RunID = *read.request.RunID
	}
	if read.request.Since != nil {
		query.Since = *read.request.Since
	}
	answer, err := h.o.Store.Read(query)
	if err != nil {
		h.refuse(w, route, chain.CodeStateNotWritable, policyDigest, read.keyIDs)
		return
	}
	h.record(EventRead, "", read.keyIDs, digestOf(read.payload))
	w.Header().Set(policyDigestHeader, policyDigest)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(answer)
}

// signed reads, verifies and checks the read, or gives the refusal code; it also gives the policy digest in force.
func (h readHandler) signed(r *http.Request, environment string) (signed, string, string) {
	raw, code := bundleBody(r)
	if code != "" {
		return signed{}, "", code
	}
	current, found, err := h.o.Policies.Current()
	if err != nil {
		return signed{}, "", chain.CodeStateNotWritable
	}
	var policy contract.TrustPolicy
	if !found || json.Unmarshal(current.Payload, &policy) != nil {
		return signed{}, "", chain.CodeRunLogNotAllowed
	}
	payload, keyIDs, code := verify(raw, policy, environment)
	if code != "" {
		return signed{}, current.Digest, code
	}
	out := signed{payload: payload, keyIDs: keyIDs}
	return out, current.Digest, h.checked(&out, current.Digest, environment)
}

// bundleBody reads the body as a run-log-read bundle: plain JSON or a bundle with no signature is run-log-unsigned,
// another media type wrong-media-type, and a body that is not a bundle of a run-log read bad-bundle.
func bundleBody(r *http.Request) ([]byte, string) {
	media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	raw, err := io.ReadAll(r.Body)
	switch {
	case chain.IsTooLarge(err):
		return nil, chain.CodeBodyTooLarge
	case err != nil:
		return nil, chain.CodeBadBundle
	case strings.EqualFold(media, "application/json") || unsigned(raw):
		return nil, chain.CodeRunLogUnsigned
	case !strings.EqualFold(media, dsse.BundleMediaType):
		return nil, chain.CodeWrongMediaType
	}
	envelope, err := dsse.EnvelopeOfBundle(raw)
	if err != nil || envelope.PayloadType != string(dsse.PayloadTypeRunLogRead) {
		return nil, chain.CodeBadBundle
	}
	return raw, ""
}

// checked checks the verified read's shape, environment, window, policy digest and nonce.
func (h readHandler) checked(out *signed, policyDigest, environment string) string {
	request, ok := readOf(out.payload)
	out.request = request
	if !ok {
		return chain.CodeBadBundle
	}
	if request.Environment != environment {
		return chain.CodeRunLogNotAllowed
	}
	until, ok := inWindow(request.IssuedAt, request.ExpiresAt, h.o.Now())
	if !ok {
		return chain.CodeRunLogExpired
	}
	if string(request.PolicyDigest) != policyDigest {
		return chain.CodeRunLogNotAllowed
	}
	fresh, err := h.o.Nonces.Take(request.Nonce, until)
	switch {
	case err != nil:
		return chain.CodeStateNotWritable
	case !fresh:
		return chain.CodeRunLogReplay
	}
	return ""
}

// refuse answers a refusal, with the policy header when one is in force, and audits it.
func (h readHandler) refuse(w http.ResponseWriter, route chain.Route, code, policyDigest string, keyIDs []string) {
	h.record(EventReadRefused, code, keyIDs, "")
	if policyDigest != "" {
		w.Header().Set(policyDigestHeader, policyDigest)
	}
	chain.WriteRefusal(w, route.Refuse(code))
}

// record appends one audit record: the event, the code, the first signer key, the read's digest and the time. A nil
// log records nothing; a log that cannot be written is logged and never changes the answer.
func (h readHandler) record(event, code string, keyIDs []string, digest string) {
	if h.o.Audit == nil {
		return
	}
	record := chain.AuditRecord{At: h.o.Now(), Event: event, Code: code, Digest: digest}
	if len(keyIDs) > 0 {
		record.KeyID = keyIDs[0]
	}
	if err := h.o.Audit.Record(record); err != nil {
		slog.Warn("the run log read could not write its audit record; check the state volume", "error", err)
	}
}

// digestOf is the sha256 digest of a read's exact payload, the digest the audit names.
func digestOf(payload []byte) string {
	sum := sha256.Sum256(payload)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// clock is the read's clock as the engine clock the limiter reads; it never sleeps.
type clock struct {
	now func() time.Time
}

func (c clock) Now() time.Time { return c.now() }

func (clock) Sleep(context.Context, time.Duration) error { return nil }
