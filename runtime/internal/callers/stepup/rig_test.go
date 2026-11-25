package stepup_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers/stepup"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/signing"
)

const (
	environment = "env-prod-1"
	issuerURL   = "https://egret.example"
	person      = "egret#user-1"
	issuerName  = "egret"
	target      = "STRIPE_KEY"
)

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) Sleep(_ context.Context, d time.Duration) error {
	c.advance(d)
	return nil
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type rig struct {
	t        *testing.T
	clock    *clock
	key      *ecdsa.PrivateKey
	gate     *stepup.Gate
	store    *stepup.MemoryStore
	audit    []stepup.AuditRecord
	sequence int64
}

func newRig(t *testing.T) *rig {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	r := &rig{t: t, clock: &clock{now: time.Unix(1_800_000_000, 0)}, key: key, store: stepup.NewMemoryStore()}
	verifier := stepup.SignedConfirmations{Issuer: issuerURL, Name: issuerName, Keys: r.keys}
	r.gate = stepup.New(stepup.Config{
		Environment: environment, Audit: func(a stepup.AuditRecord) { r.audit = append(r.audit, a) },
	}, r.store, r.clock, verifier)
	return r
}

func (r *rig) keys(kid string) (signing.JWK, error) {
	if kid != "k1" {
		return signing.JWK{}, errors.New("unknown key")
	}
	return signing.JWK{Public: &r.key.PublicKey}, nil
}

// confirm is a confirmation Egret signs for a challenge: a DSSE envelope with the confirmation payload type, living two
// minutes, with a fresh nonce and the next sequence.
func (r *rig) confirm(c stepup.Challenge, mutate func(*stepup.ConfirmationClaims)) string {
	r.t.Helper()
	now := r.clock.Now()
	r.sequence++
	claims := stepup.ConfirmationClaims{
		Issuer: issuerURL, Audience: environment, Subject: "user-1", Challenge: c.ID, ActionDigest: c.Digest,
		AMR: []string{stepup.MethodPasskey}, AuthTime: now.Unix(), ContractVersion: stepup.ContractVersion,
		Freshness: egret.NewFreshness(now, 2*time.Minute, r.sequence),
	}
	if mutate != nil {
		mutate(&claims)
	}
	signer, err := dsse.NewSigner("k1", dsse.SchemeECDSAP256SHA256, r.key)
	if err != nil {
		r.t.Fatal(err)
	}
	envelope, err := egret.SignDocument(signer, dsse.PayloadTypeC9Confirmation, claims)
	if err != nil {
		r.t.Fatal(err)
	}
	return string(envelope)
}

// at is a time in the UTC form a document's freshness carries.
func at(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

func (r *rig) challenge(a stepup.Action) stepup.Challenge {
	r.t.Helper()
	c, err := r.gate.Challenge(context.Background(), person, a)
	if err != nil {
		r.t.Fatal(err)
	}
	return c
}

func secretAction(body string) stepup.Action {
	return stepup.Action{Kind: stepup.KindSecret, Target: target, BodyHash: stepup.BodyHash([]byte(body))}
}

type served struct {
	status int
	body   map[string]any
}

func (r *rig) call(kind stepup.Kind, body string, headers map[string]string, signed *stepup.Signed) served {
	r.t.Helper()
	ran := false
	handler := r.gate.Require(kind, func(*http.Request) string { return target })(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			ran = true
			w.WriteHeader(http.StatusNoContent)
		}))
	request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/secrets/"+target,
		strings.NewReader(body))
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	if signed != nil {
		request = request.WithContext(stepup.WithSigned(request.Context(), *signed))
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	out := served{status: recorder.Code}
	if recorder.Code != http.StatusNoContent {
		_ = json.Unmarshal(recorder.Body.Bytes(), &out.body)
	}
	if ran != (recorder.Code == http.StatusNoContent) {
		r.t.Fatalf("the route ran = %v with status %d", ran, recorder.Code)
	}
	return out
}

// must fails the test with a message when a condition does not hold.
func must(t *testing.T, ok bool, format string, args ...any) {
	t.Helper()
	if !ok {
		t.Fatalf(format, args...)
	}
}

func (r *rig) signed(authAgo time.Duration) *stepup.Signed {
	now := r.clock.Now()
	return &stepup.Signed{Person: person, AuthTime: now.Add(-authAgo), AMR: []string{stepup.MethodPasskey}}
}
