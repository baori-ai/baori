package erase

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// Target is what one erase reaches: the scope, the environment, the case fingerprint (scope case) or the subject
// (scope subject), and the request reference. It never holds the case's content. The subject's kind and id reach the
// parts so they can find the person; they are never written to a receipt or a log.
type Target struct {
	Scope       string
	Environment string
	Fingerprint string
	Subject     Subject
	// Digest is the subject's salted digest as the guard keys the person, which the guard's subject erase gives back.
	// Files on this server are matched by it, never by the subject's id. Empty until the guard answered.
	Digest string
	Ref    string
	// digest is the request's payload digest: a nonce is held for one request only, and a receipt answers it only.
	digest string
}

// Subject is the person a subject erase names, as the application knows them. It logs as a placeholder only.
type Subject struct {
	Kind string
	ID   string
}

// LogValue keeps the subject out of every log line.
func (Subject) LogValue() slog.Value { return slog.StringValue("[subject]") }

// Part is one place on the server an erase reaches, such as the case files, run logs, held messages or people
// documents. Erase gives how many records it removed; a part that does not hold the scope removes none.
type Part interface {
	Name() string
	Erase(ctx context.Context, target Target) (int, error)
}

// Holder names copies the erase cannot reach that still hold the target until a date: the signed releases a rollback
// keeps and the backups.
type Holder interface {
	Held(ctx context.Context, target Target, at time.Time) ([]contract.EraseReceiptHeldCopyDef, error)
}

// Subjects erases a subject from every store the guard's subject registry reaches (memory, runs, knowledge, entry
// versions, learning cases, the Brain picture, knowledge homes, run logs, shadow answers and every store a module
// registered) and gives the subject's digest with what each store erased.
type Subjects interface {
	EraseSubject(ctx context.Context, target Target) (Reached, error)
}

// Reached is what the guard's subject erase removed: the subject's digest and each store with its count.
type Reached struct {
	Digest string
	Parts  []contract.EraseReceiptErasedPartDef
}

// SubjectsPart is the receipt name of the guard's stores when the guard could not be reached.
const SubjectsPart = "guard_stores"

// Options is what the erase route needs: the policy store whose policy in force decides who may erase, the
// environment this server serves (empty serves any the policy names), the salt receipts fingerprint the target with
// (it never leaves the server; empty refuses every erase), the guard's subject registry, the parts and holders, the
// records, the audit log, the clock and the per-caller limiter.
type Options struct {
	Policies    chain.PolicyStore
	Environment string
	Salt        []byte
	Subjects    Subjects
	Parts       []Part
	Holders     []Holder
	Records     *Records
	Audit       *chain.AuditLog
	Now         func() time.Time
	Limiter     *chain.Limiter
}

type handler struct {
	o  Options
	mu *sync.Mutex
}

// NewHandler is the erase route (FR-46), behind its limiter and 64 KiB body limit. Mount it on Pattern.
func NewHandler(o Options) http.Handler {
	if o.Records == nil {
		o.Records = &Records{}
	}
	if o.Subjects == nil {
		o.Subjects = Guard{}
	}
	route := Route()
	limiter := o.Limiter
	if limiter == nil {
		limiter = chain.NewLimiter(clock{now: o.Now})
	}
	return chain.Limit(route, limiter, chain.BodyLimit(route, handler{o: o, mu: &sync.Mutex{}}))
}

// ServeHTTP checks, in this order: the path scope (erase-bad-scope) and environment (erase-not-allowed), that the
// server can erase (erase-not-ready), an unsigned body (erase-unsigned), the media type, the bundle (bad-bundle), a
// signature by a key the policy in force allows to erase on the environment (erase-not-allowed), the request's shape
// (bad-bundle), that it names this environment, project and policy (erase-not-allowed), its time (erase-expired) and
// its nonce unused by another request (erase-replay). The same request again within its time answers its receipt with
// 200; otherwise it erases from the guard's subject registry and every part, writes the erase-request audit event and
// answers the receipt with 201.
func (h handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()
	target, keyID, code := h.admitted(r)
	if code != "" {
		h.refuse(w, code, keyID)
		return
	}
	receipt, done, err := h.o.Records.Receipt(target.digest)
	switch {
	case err != nil:
		h.refuse(w, CodeNotReady, keyID)
		return
	case done:
		h.answer(w, http.StatusOK, target, receipt)
		return
	}
	held, err := h.held(r.Context(), target)
	if err != nil {
		h.refuse(w, CodeNotReady, keyID)
		return
	}
	receipt = h.erase(r.Context(), target, held)
	if !shaped("erase-receipt", mustJSON(receipt)) || h.o.Records.Keep(target.digest, receipt) != nil {
		h.refuse(w, CodeNotReady, keyID)
		return
	}
	h.record("", keyID, target.Ref)
	h.answer(w, http.StatusCreated, target, receipt)
}

// admitted reads, verifies and checks the request into its target, or gives the refusal code and the signer key id.
func (h handler) admitted(r *http.Request) (Target, string, string) {
	target, code := h.path(r)
	if code != "" {
		return Target{}, "", code
	}
	raw, code := bundleBody(r)
	if code != "" {
		return Target{}, "", code
	}
	current, found, err := h.o.Policies.Current()
	if err != nil {
		return Target{}, "", CodeNotReady
	}
	var policy contract.TrustPolicy
	if !found || json.Unmarshal(current.Payload, &policy) != nil {
		return Target{}, "", CodeNotAllowed
	}
	payload, keyIDs, code := verify(raw, policy, target.Environment)
	if code != "" {
		return Target{}, "", code
	}
	request, ok := requestOf(payload)
	if !ok {
		return Target{}, keyIDs[0], chain.CodeBadBundle
	}
	target, code = targetOf(target, request, payload)
	if code != "" {
		return Target{}, keyIDs[0], code
	}
	return target, keyIDs[0], h.checked(request, policy, current.Digest, target)
}

// maxNonce is the longest nonce whose reference, er: and the nonce, fits a receipt's request_ref.
const maxNonce = 125

// targetOf fills the target from the verified request: its scope (case when absent), which must equal a path scope
// (erase-bad-scope); the case fingerprint or the subject; the reference er: and the nonce, as the laptop derives it.
func targetOf(target Target, request contract.EraseRequest, payload []byte) (Target, string) {
	scope := ScopeCase
	if request.Scope != nil {
		scope = *request.Scope
	}
	switch {
	case target.Scope != "" && target.Scope != scope:
		return Target{}, CodeBadScope
	case len(request.Nonce) > maxNonce:
		return Target{}, chain.CodeBadBundle
	}
	target.Scope, target.Ref, target.digest = scope, "er:"+request.Nonce, chain.DigestOf(payload)
	if request.CaseFingerprint != nil {
		target.Fingerprint = string(*request.CaseFingerprint)
	}
	if request.Subject != nil {
		target.Subject = Subject{Kind: request.Subject.Kind, ID: request.Subject.ID}
	}
	return target, ""
}

// path reads the scope, if the path names one (erase-bad-scope), and the environment (erase-not-allowed) from the
// path, and refuses every erase while the server has no salt (erase-not-ready).
func (h handler) path(r *http.Request) (Target, string) {
	scope := r.PathValue("scope")
	if scope != "" && scope != ScopeCase && scope != ScopeSubject {
		return Target{}, CodeBadScope
	}
	environment, ok := Route().Environment(r)
	switch {
	case !ok || (h.o.Environment != "" && environment != h.o.Environment):
		return Target{}, CodeNotAllowed
	case len(h.o.Salt) == 0:
		return Target{}, CodeNotReady
	}
	return Target{Scope: scope, Environment: environment}, ""
}

// checked refuses a request that does not name this environment, project and policy, one out of its time, and one
// whose nonce another request used. The same request again within its time passes, so it answers its receipt; an
// expired one is refused even when it ran, so an old receipt never answers a new request.
func (h handler) checked(request contract.EraseRequest, policy contract.TrustPolicy, digest string, target Target,
) string {
	if request.Environment != target.Environment || request.Application != policy.Project ||
		string(request.PolicyDigest) != digest {
		return CodeNotAllowed
	}
	now := h.o.Now()
	until, inTime := inWindow(request.IssuedAt, now)
	if !inTime {
		return CodeExpired
	}
	fresh, err := h.o.Records.Take(request.Nonce, target.digest, until, now)
	switch {
	case err != nil:
		return CodeNotReady
	case !fresh:
		return CodeReplay
	}
	return ""
}

// held lists every copy that still holds the target, before anything is erased, so a receipt is never written
// without them.
func (h handler) held(ctx context.Context, target Target) ([]contract.EraseReceiptHeldCopyDef, error) {
	held := []contract.EraseReceiptHeldCopyDef{}
	for _, holder := range h.o.Holders {
		copies, err := holder.Held(ctx, target, h.o.Now())
		if err != nil {
			slog.Warn("an erase could not list the copies that still hold it, so it erased nothing; check the "+
				"backup and release listing", "request", target.Ref, "error", err)
			return nil, err
		}
		held = append(held, copies...)
	}
	return held, nil
}

// erase runs the guard's subject registry for a subject, then every part, and gives the receipt: a part that fails is
// listed with one failed record and the next step, and the others still run. Parts with one name are listed once.
func (h handler) erase(ctx context.Context, target Target, held []contract.EraseReceiptHeldCopyDef,
) contract.EraseReceipt {
	parts := []contract.EraseReceiptErasedPartDef{}
	if target.Scope == ScopeSubject {
		var reached []contract.EraseReceiptErasedPartDef
		target, reached = h.subjects(ctx, target)
		parts = append(parts, reached...)
	}
	for _, part := range h.o.Parts {
		removed, err := part.Erase(ctx, target)
		parts = append(parts, erasedPart(target, part.Name(), removed, err))
	}
	return contract.EraseReceipt{
		SchemaVersion: "1.0.0", DocType: "baori.erase-receipt", RequestRef: target.Ref, Scope: target.Scope,
		SubjectFingerprint: fingerprint(h.o.Salt, target),
		ErasedAt:           contract.UtcTime(h.o.Now().UTC().Format(time.RFC3339Nano)), Parts: merged(parts),
		StillHeld: held,
	}
}

// subjects erases the subject from the guard's registry and gives the target with the subject's digest, so the parts
// here match by it. A guard that is not wired or cannot be reached is listed as one failed part, guard_stores.
func (h handler) subjects(ctx context.Context, target Target) (Target, []contract.EraseReceiptErasedPartDef) {
	reached, err := h.o.Subjects.EraseSubject(ctx, target)
	if err != nil {
		return target, []contract.EraseReceiptErasedPartDef{erasedPart(target, SubjectsPart, 0, err)}
	}
	target.Digest = reached.Digest
	return target, reached.Parts
}

// erasedPart is one part's line on the receipt; a part that failed carries one failed record and the next step.
func erasedPart(target Target, name string, removed int, err error) contract.EraseReceiptErasedPartDef {
	erased := contract.EraseReceiptErasedPartDef{Part: contract.Name(name), Erased: int64(max(removed, 0))}
	if err != nil {
		slog.Warn("an erase could not reach a part; it is listed as failed on the receipt",
			"request", target.Ref, "part", name, "error", err)
		next := "The " + name + " part could not be erased. Fix what the server log names for this request, " +
			"then send a new erase request."
		erased.Failed, erased.NextStep = 1, &next
	}
	return erased
}

// merged lists each part name once, in the order first seen, adding the counts of parts with the same name.
func merged(parts []contract.EraseReceiptErasedPartDef) []contract.EraseReceiptErasedPartDef {
	out := make([]contract.EraseReceiptErasedPartDef, 0, len(parts))
	for _, part := range parts {
		at := slices.IndexFunc(out, func(p contract.EraseReceiptErasedPartDef) bool { return p.Part == part.Part })
		if at < 0 {
			out = append(out, part)
			continue
		}
		out[at].Erased += part.Erased
		out[at].Failed += part.Failed
		if out[at].NextStep == nil {
			out[at].NextStep = part.NextStep
		}
	}
	return out
}

// fingerprint is the salted fingerprint a receipt names the target by: an HMAC under the server's salt of the scope
// and the case fingerprint, or of the scope and the subject's kind and id.
func fingerprint(salt []byte, target Target) contract.Digest {
	named := target.Fingerprint
	if target.Scope == ScopeSubject {
		named = target.Subject.Kind + "\x00" + target.Subject.ID
	}
	mac := hmac.New(sha256.New, salt)
	mac.Write([]byte(target.Scope + "\x00" + named))
	return contract.Digest("sha256:" + hex.EncodeToString(mac.Sum(nil)))
}

func mustJSON(value any) []byte {
	raw, _ := json.Marshal(value)
	return raw
}

// answered is the body of an erase that ran: the receipt, the case fingerprints the erase removed so a laptop can
// sweep its own copies, and one sentence.
type answered struct {
	Receipt     contract.EraseReceipt `json:"receipt"`
	ErasedCases []string              `json:"erased_cases"`
	Sentence    string                `json:"sentence"`
}

// answer writes the receipt. A case erase every part ran for lists its case as erased.
func (h handler) answer(w http.ResponseWriter, status int, target Target, receipt contract.EraseReceipt) {
	body := answered{Receipt: receipt, ErasedCases: []string{}, Sentence: "The receipt lists each part this server " +
		"reached with what it erased, any part it could not erase, and the copies that still hold it until their dates."}
	if target.Scope == ScopeCase && !slices.ContainsFunc(receipt.Parts, func(p contract.EraseReceiptErasedPartDef) bool {
		return p.Failed > 0
	}) {
		body.ErasedCases = append(body.ErasedCases, target.Fingerprint)
	}
	writeJSON(w, status, body)
}

// refuse answers a refusal and audits it.
func (h handler) refuse(w http.ResponseWriter, code, keyID string) {
	h.record(code, keyID, "")
	writeRefusal(w, code)
}

// record appends one erase-request audit event: the code of a refusal, the signer key and the request reference. A
// nil log records nothing; a log that cannot be written is logged and never changes the answer.
func (h handler) record(code, keyID, ref string) {
	if h.o.Audit == nil {
		return
	}
	err := h.o.Audit.Record(chain.AuditRecord{
		At: h.o.Now(), Event: chain.EventEraseRequest, Code: code, KeyID: keyID, Digest: ref,
	})
	if err != nil {
		slog.Warn("the erase could not write its audit record; check the state volume", "error", err)
	}
}

// clock is the route's clock as the engine clock the limiter reads; it never sleeps.
type clock struct {
	now func() time.Time
}

func (c clock) Now() time.Time { return c.now() }

func (clock) Sleep(context.Context, time.Duration) error { return nil }
