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
	t     *testing.T
	clock *clock
	key   *ecdsa.PrivateKey
	gate  *stepup.Gate
	store *stepup.MemoryStore
	audit []stepup.AuditRecord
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

func (r *rig) confirm(c stepup.Challenge, mutate func(*stepup.ConfirmationClaims)) string {
	r.t.Helper()
	now := r.clock.Now()
	claims := stepup.ConfirmationClaims{
		Issuer: issuerURL, Audience: environment, Subject: "user-1", Challenge: c.ID, ActionDigest: c.Digest,
		AMR: []string{stepup.MethodPasskey}, AuthTime: now.Unix(), IssuedAt: now.Unix(),
		Expires: now.Add(2 * time.Minute).Unix(), ContractVersion: stepup.ContractVersion,
	}
	if mutate != nil {
		mutate(&claims)
	}
	token, err := signing.SignJWT(r.key, "k1", claims)
	if err != nil {
		r.t.Fatal(err)
	}
	return token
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
