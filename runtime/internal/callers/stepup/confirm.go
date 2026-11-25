package stepup

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sync"
	"time"
)

// The headers a retried guarded call carries: the challenge it redeems and, when the caller holds one, the
// confirmation. A browser carries the challenge only; the confirmation is held server side.
const (
	HeaderChallenge    = "Baori-Step-Up"
	HeaderConfirmation = "Baori-Confirmation"
)

// bodyLimit is the most of a guarded call's body that is read to hash it.
const bodyLimit = 1 << 20

// The answer codes of the gate, under the codeField of the answer body.
const (
	codeField          = "code"
	CodeStepUpRequired = "step_up_required"
	CodeSignInRequired = "sign_in_required"
	CodeMismatch       = "confirmation_mismatch"
	CodeUsed           = "challenge_used"
	CodeExpired        = "challenge_expired"
)

// The outcomes an audit record names.
const (
	OutcomeAsked     = "asked"
	OutcomeConfirmed = "confirmed"
	OutcomeKeyed     = "operator-key"
)

// AuditRecord is one step-up result: who, which kind and target, the outcome, the method and when. It never holds a
// confirmation, a body or a secret value.
type AuditRecord struct {
	Who     string
	Kind    Kind
	Target  string
	Outcome string
	Method  string
	At      time.Time
}

// AuditKeyed records a guarded action an operator key performed: the key's name, the kind, the target and when. A
// machine credential is never asked to step up, so each such action is audited instead.
func (g *Gate) AuditKeyed(who string, kind Kind, target string) {
	g.audit(AuditRecord{Who: who, Kind: kind, Target: target, Outcome: OutcomeKeyed, At: g.clock.Now()})
}

func (g *Gate) audit(r AuditRecord) {
	if g.cfg.Audit != nil {
		g.cfg.Audit(r)
	}
}

type signedKey struct{}

// WithSigned gives a request context the signed-in person, as the console session and its identity statement say.
func WithSigned(ctx context.Context, s Signed) context.Context {
	return context.WithValue(ctx, signedKey{}, s)
}

// SignedFrom gives the signed-in person a context carries.
func SignedFrom(ctx context.Context) (Signed, bool) {
	s, ok := ctx.Value(signedKey{}).(Signed)
	return s, ok && s.Person != ""
}

// Require wraps a guarded route of one kind: a kind not on the closed list refuses every call, a call with no
// signed-in person is refused, a call carrying no challenge gets a new one bound to its exact action and a 401, and a
// call carrying a challenge redeems it for its exact action before the route runs. The kind is asked again every time.
func (g *Gate) Require(kind Kind, target func(*http.Request) string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			signed, ok := SignedFrom(r.Context())
			if !kind.Valid() {
				answer(w, http.StatusForbidden, map[string]any{codeField: CodeMismatch})
				return
			}
			if !ok {
				answer(w, http.StatusUnauthorized, map[string]any{codeField: CodeSignInRequired})
				return
			}
			body, err := io.ReadAll(io.LimitReader(r.Body, bodyLimit))
			if err != nil {
				answer(w, http.StatusBadRequest, map[string]any{codeField: "unreadable_body"})
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
			action := Action{Kind: kind, Target: target(r), BodyHash: BodyHash(body)}
			id := r.Header.Get(HeaderChallenge)
			if id == "" {
				g.ask(r.Context(), w, signed.Person, action)
				return
			}
			if err := g.redeemFor(r.Context(), signed.Person, id, r.Header.Get(HeaderConfirmation), action); err != nil {
				refuse(w, err)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RedeemFor redeems a challenge for one action only for the person it was made for, so another person's challenge is
// a mismatch.
func (g *Gate) RedeemFor(ctx context.Context, person, id, confirmation string, a Action) error {
	return g.redeemFor(ctx, person, id, confirmation, a)
}

// Ask answers a call with a new challenge for one person and one action: 401 step_up_required naming the challenge.
func (g *Gate) Ask(ctx context.Context, w http.ResponseWriter, person string, a Action) {
	g.ask(ctx, w, person, a)
}

// Refuse answers a refused redeem: 410 for a used or expired challenge, 403 for anything else.
func Refuse(w http.ResponseWriter, err error) {
	refuse(w, err)
}

// redeemFor redeems a challenge only for the person it was made for, so another person's challenge is a mismatch.
func (g *Gate) redeemFor(ctx context.Context, person, id, confirmation string, a Action) error {
	record, err := g.store.Challenge(ctx, id)
	if err != nil || record.Person != person {
		return ErrMismatch
	}
	return g.Redeem(ctx, id, confirmation, a)
}

func (g *Gate) ask(ctx context.Context, w http.ResponseWriter, person string, a Action) {
	challenge, err := g.Challenge(ctx, person, a)
	if err != nil {
		answer(w, http.StatusServiceUnavailable, map[string]any{codeField: "step_up_unavailable"})
		return
	}
	answer(w, http.StatusUnauthorized, map[string]any{
		codeField: CodeStepUpRequired,
		"challenge": map[string]any{
			"id": challenge.ID, "url": challenge.URL, "expiresAt": challenge.ExpiresAt.UTC().Format(time.RFC3339),
		},
	})
}

// Screen wraps a sensitive screen: it opens while the sign-in is fresh by auth_time and amr, asks for a step-up once
// idle for the idle window, and asks for a new sign-in at the most a sign-in vouches for.
func (g *Gate) Screen(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		signed, ok := SignedFrom(r.Context())
		switch {
		case !ok || g.Judge(signed) == VerdictSignIn:
			answer(w, http.StatusUnauthorized, map[string]any{codeField: CodeSignInRequired})
		case g.Judge(signed) == VerdictStepUp:
			answer(w, http.StatusUnauthorized, map[string]any{codeField: CodeStepUpRequired})
		default:
			next.ServeHTTP(w, r)
		}
	})
}

// Status is the HTTP code a redeem error answers with: 410 for a used or expired challenge or a confirmation taken
// before, 401 for a confirmation sent as a compact JWS, so the person signs in again, and 403 for anything else.
func Status(err error) (int, string) {
	switch {
	case errors.Is(err, ErrUsed):
		return http.StatusGone, CodeUsed
	case errors.Is(err, ErrExpired):
		return http.StatusGone, CodeExpired
	case errors.Is(err, ErrReplay):
		return http.StatusGone, CodeReplay
	case errors.Is(err, ErrOlder):
		return http.StatusGone, CodeOlder
	case errors.Is(err, ErrJWSRefused):
		return http.StatusUnauthorized, CodeJWSRefused
	default:
		return http.StatusForbidden, CodeMismatch
	}
}

func refuse(w http.ResponseWriter, err error) {
	status, code := Status(err)
	body := map[string]any{codeField: code}
	if code == CodeJWSRefused {
		body["sentence"] = SentenceJWS
	}
	answer(w, status, body)
}

func answer(w http.ResponseWriter, status int, body map[string]any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// MemoryStore keeps challenges in memory, for tests and a single dev guard only. A served guard wires the durable
// store in internal/store/sqlstore/stepuptable, so every replica sees one challenge and it is spent once.
type MemoryStore struct {
	mu   sync.Mutex
	held map[string]Record
}

// NewMemoryStore returns an empty store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{held: map[string]Record{}}
}

// SaveChallenge keeps a challenge, purging every challenge already expired a lifetime ago.
func (m *MemoryStore) SaveChallenge(_ context.Context, r Record) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, kept := range m.held {
		if kept.ExpiresAt.Add(kept.ExpiresAt.Sub(kept.CreatedAt)).Before(r.CreatedAt) {
			delete(m.held, id)
		}
	}
	m.held[r.ID] = r
	return nil
}

// Challenge gives a kept challenge.
func (m *MemoryStore) Challenge(_ context.Context, id string) (Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.held[id]
	if !ok {
		return Record{}, ErrUnknown
	}
	return r, nil
}

// HoldConfirmation keeps a confirmation for a challenge that is not used yet.
func (m *MemoryStore) HoldConfirmation(_ context.Context, id, confirmation string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.held[id]
	if !ok || r.Used {
		return ErrUnknown
	}
	r.Confirmation = confirmation
	m.held[id] = r
	return nil
}

// UseChallenge marks a challenge used and drops its held confirmation, saying false when it already was used.
func (m *MemoryStore) UseChallenge(_ context.Context, id string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.held[id]
	if !ok {
		return false, ErrUnknown
	}
	if r.Used {
		return false, nil
	}
	r.Used, r.Confirmation = true, ""
	m.held[id] = r
	return true, nil
}
