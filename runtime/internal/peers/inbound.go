package peers

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/egret"
)

// maxCall is the most of a call's body the callee reads.
const maxCall = 1 << 20

// The sentences a call is refused with before the front door.
const (
	NoListSentence    = "This runtime holds no verified who-may-call-whom list, so it refuses every call."
	NotListedSentence = "The caller is not on the who-may-call-whom list for this entry."
	BadCallSentence   = "The call between agents is not signed, or its signature, time or nonce does not check."
	NoKeySentence     = "A call between agents carries an Idempotency-Key."
)

// Inbound is the callee's one route for calls between agents. It checks the caller's signature, its nonce and the list
// before the front door, then lands the call on the front door as caller kind agent with the agent key, and signs the
// front door's answer.
type Inbound struct {
	Environment string
	Signer      cryptojob.PrivateKey
	AgentKey    string
	List        *List
	Front       http.Handler
	Nonces      *egret.NonceGuard
	Clock       func() time.Time
	Logger      *slog.Logger
}

// NewInbound checks the inbound handler has all it needs: the key it signs replies with, the value of the key named
// with door.AgentPrefix that the front door admits it with, the list and the front door.
func NewInbound(in Inbound) (*Inbound, error) {
	if in.Environment == "" || in.Signer == nil || in.AgentKey == "" || in.List == nil || in.Front == nil {
		return nil, errors.New("peers: the inbound route needs its environment, signing key, agent key, list and " +
			"front door")
	}
	if in.Nonces == nil {
		in.Nonces = egret.NewNonceGuard()
	}
	if in.Clock == nil {
		in.Clock = time.Now
	}
	if in.Logger == nil {
		in.Logger = slog.New(slog.DiscardHandler)
	}
	return &in, nil
}

// ServeHTTP serves one call between agents.
func (in *Inbound) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	entry := EntryName(r.PathValue("entry"))
	caller := r.Header.Get(EnvironmentHeader)
	sig, _ := readSignature(r.Header)
	reply := func(status int, header http.Header, body []byte) {
		in.reply(w, sig, status, header, body)
		in.audit(caller, entry, status)
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxCall))
	if err != nil {
		reply(sentence(http.StatusBadRequest, BadCallSentence))
		return
	}
	if status, text, refused := in.check(caller, entry, sig, body); refused {
		reply(sentence(status, text))
		return
	}
	if r.Header.Get(door.IdempotencyKey) == "" {
		reply(sentence(http.StatusBadRequest, NoKeySentence))
		return
	}
	reply(in.land(r, caller, entry, body))
}

func (in *Inbound) check(caller, entry string, sig egret.Signature, body []byte) (int, string, bool) {
	public, err := in.List.Allow(caller, entry)
	switch {
	case errors.Is(err, ErrNoList):
		return http.StatusServiceUnavailable, NoListSentence, true
	case err != nil:
		return http.StatusForbidden, NotListedSentence, true
	}
	if sig.Method != http.MethodPost || sig.Path != target(in.Environment, entry) {
		return http.StatusUnauthorized, BadCallSentence, true
	}
	if _, err := egret.VerifyRequest(public, sig, body, in.Clock(), in.Nonces.Seen); err != nil {
		if errors.Is(err, cryptojob.ErrBelowFloor) {
			in.Logger.Warn("a call between agents was refused", slog.String("caller", caller), slog.String("why", err.Error()))
		}
		return http.StatusUnauthorized, BadCallSentence, true
	}
	return 0, "", false
}

// land serves the verified call through the front door at the entry's own address, as the agent key, with the
// idempotency key kept apart per caller so two callers never share a run.
func (in *Inbound) land(r *http.Request, caller, entry string, body []byte) (int, http.Header, []byte) {
	inner := r.Clone(door.WithAgentCall(r.Context()))
	inner.URL.Path, inner.URL.RawPath, inner.RequestURI = "/"+entry, "", ""
	inner.Body, inner.ContentLength = io.NopCloser(bytes.NewReader(body)), int64(len(body))
	inner.Header.Set("Authorization", "Bearer "+in.AgentKey)
	inner.Header.Set(door.IdempotencyKey, "peer:"+caller+":"+r.Header.Get(door.IdempotencyKey))
	inner.Header.Set("Prefer", "wait=25")
	inner.Header.Del(SignatureHeader)
	recorded := &recorder{header: http.Header{}, status: http.StatusOK}
	in.Front.ServeHTTP(recorded, inner)
	return recorded.status, recorded.header, recorded.body.Bytes()
}

func sentence(status int, text string) (int, http.Header, []byte) {
	body, _ := json.Marshal(map[string]string{"error": text})
	return status, http.Header{"Content-Type": {"application/json"}}, body
}

// reply signs the answer with this runtime's key over its status, the call's target and nonce, and its body. It sends
// the answer with nosniff and as JSON when the front door named no type, so a body is never read as a page.
func (in *Inbound) reply(w http.ResponseWriter, sig egret.Signature, status int, header http.Header, body []byte) {
	for _, name := range []string{"Content-Type", "Location", "Retry-After", door.Replayed} {
		if value := header.Get(name); value != "" {
			w.Header().Set(name, value)
		}
	}
	signed, err := egret.SignRequest(in.Signer, egret.Suite(), replyMethod(status), sig.Path, body, in.Clock(), sig.Nonce)
	if err == nil {
		_ = signed.SetHeaders(w.Header())
	}
	w.Header().Set(EnvironmentHeader, in.Environment)
	out := w
	out.Header().Set("X-Content-Type-Options", "nosniff")
	if out.Header().Get("Content-Type") == "" {
		out.Header().Set("Content-Type", "application/json")
	}
	out.WriteHeader(status)
	_, _ = out.Write(body)
}

// audit records who called which entry and what came of it, never a key or a body.
func (in *Inbound) audit(caller, entry string, status int) {
	in.Logger.Info("a call between agents", slog.String("caller", caller), slog.String("callee", in.Environment),
		slog.String("entry", entry), slog.Int("status", status), slog.Time("at", in.Clock()))
}

// recorder holds the front door's answer so it is signed before any of it is sent.
type recorder struct {
	header http.Header
	status int
	wrote  bool
	body   bytes.Buffer
}

func (r *recorder) Header() http.Header {
	return r.header
}

func (r *recorder) WriteHeader(status int) {
	if !r.wrote {
		r.status, r.wrote = status, true
	}
}

func (r *recorder) Write(data []byte) (int, error) {
	r.wrote = true
	return r.body.Write(data)
}
