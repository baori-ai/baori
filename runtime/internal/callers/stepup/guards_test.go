package stepup_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers/stepup"
)

func TestRedeemRefusals(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	action := secretAction(`{}`)
	if err := r.gate.Redeem(ctx, "nope", "x", action); !errors.Is(err, stepup.ErrUnknown) {
		t.Fatalf("unknown challenge: %v", err)
	}
	cases := []struct {
		name   string
		mutate func(*stepup.ConfirmationClaims)
	}{
		{"issuer", func(c *stepup.ConfirmationClaims) { c.Issuer = "https://other" }},
		{"audience", func(c *stepup.ConfirmationClaims) { c.Audience = "env-other" }},
		{"challenge", func(c *stepup.ConfirmationClaims) { c.Challenge = "other" }},
		{"digest", func(c *stepup.ConfirmationClaims) { c.ActionDigest = "00" }},
		{"subject", func(c *stepup.ConfirmationClaims) { c.Subject = "user-2" }},
		{"version", func(c *stepup.ConfirmationClaims) { c.ContractVersion = "2" }},
		{"long life", func(c *stepup.ConfirmationClaims) { c.ExpiresAt = at(time.Unix(c.AuthTime, 0).Add(time.Hour)) }},
		{"expired", func(c *stepup.ConfirmationClaims) {
			issued := time.Unix(c.AuthTime, 0).Add(-10 * time.Minute)
			c.IssuedAt, c.ExpiresAt = at(issued), at(issued.Add(2*time.Minute))
		}},
		{"method", func(c *stepup.ConfirmationClaims) { c.AMR = []string{"pwd"} }},
		{"old sign-in", func(c *stepup.ConfirmationClaims) { c.AuthTime -= 3600 }},
		{"future sign-in", func(c *stepup.ConfirmationClaims) { c.AuthTime += 3600 }},
	}
	for _, tc := range cases {
		c := r.challenge(action)
		if err := r.gate.Redeem(ctx, c.ID, r.confirm(c, tc.mutate), action); !errors.Is(err, stepup.ErrMismatch) {
			t.Fatalf("%s: got %v", tc.name, err)
		}
	}
	unreadable(t, r, action)
}

// unreadable proves a confirmation shaped as a compact JWS is jws-refused, garbage or none is a mismatch, and a late
// redeem is expired.
func unreadable(t *testing.T, r *rig, action stepup.Action) {
	t.Helper()
	ctx := context.Background()
	c := r.challenge(action)
	for confirmation, want := range map[string]error{
		"not.a.token": stepup.ErrJWSRefused, "{}": stepup.ErrMismatch, "": stepup.ErrMismatch,
	} {
		if err := r.gate.Redeem(ctx, c.ID, confirmation, action); !errors.Is(err, want) {
			t.Fatalf("confirmation %q answered %v, want %v", confirmation, err, want)
		}
	}
	r.clock.advance(stepup.DefaultChallengeTTL)
	if err := r.gate.Redeem(ctx, c.ID, r.confirm(c, nil), action); !errors.Is(err, stepup.ErrExpired) {
		t.Fatalf("late redeem: %v", err)
	}
}

func TestHeldConfirmationAndGuards(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	action := secretAction(`{}`)
	c := r.challenge(action)
	if err := r.gate.Hold(ctx, c.ID, r.confirm(c, nil)); err != nil {
		t.Fatal(err)
	}
	if err := r.gate.Redeem(ctx, c.ID, "", action); err != nil {
		t.Fatalf("a held confirmation was refused: %v", err)
	}
	if err := r.gate.Hold(ctx, c.ID, "x"); err == nil {
		t.Fatal("a used challenge took a held confirmation")
	}
	if err := r.gate.Hold(ctx, "nope", "x"); err == nil {
		t.Fatal("an unknown challenge took a held confirmation")
	}
	if _, err := r.store.UseChallenge(ctx, "nope"); err == nil {
		t.Fatal("an unknown challenge was used")
	}
	if _, err := r.gate.Challenge(ctx, person, stepup.Action{Kind: "rename"}); !errors.Is(err, stepup.ErrInvalidKind) {
		t.Fatalf("an unlisted kind: %v", err)
	}
	if _, err := r.gate.Challenge(ctx, "", action); !errors.Is(err, stepup.ErrNoPerson) {
		t.Fatalf("no person: %v", err)
	}
	if got := r.call(stepup.KindSecret, `{}`, nil, nil); got.body["code"] != stepup.CodeSignInRequired {
		t.Fatalf("no signed-in person: %v", got.body)
	}
	unknown := map[string]string{stepup.HeaderChallenge: "nope"}
	if got := r.call(stepup.KindSecret, `{}`, unknown, r.signed(0)); got.status != http.StatusForbidden {
		t.Fatalf("an unknown challenge header: %d", got.status)
	}
}

func TestUnlistedKindRefusesEveryCall(t *testing.T) {
	r := newRig(t)
	if got := r.call("rename", `{}`, nil, r.signed(0)); got.status != http.StatusForbidden {
		t.Fatalf("an unlisted kind answered %d", got.status)
	}
}

type failingStore struct{ *stepup.MemoryStore }

func (failingStore) SaveChallenge(context.Context, stepup.Record) error { return errors.New("down") }

type racingStore struct{ *stepup.MemoryStore }

func (racingStore) UseChallenge(context.Context, string) (bool, error) { return false, nil }

func TestStoreFailures(t *testing.T) {
	r := newRig(t)
	verifier := stepup.SignedConfirmations{Issuer: issuerURL, Name: issuerName, Keys: r.keys}
	down := stepup.New(stepup.Config{Environment: environment}, failingStore{stepup.NewMemoryStore()}, r.clock, verifier)
	handler := down.Require(stepup.KindDeploy, func(*http.Request) string { return "release" })(http.NotFoundHandler())
	request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/", strings.NewReader("{}"))
	request = request.WithContext(stepup.WithSigned(request.Context(), *r.signed(0)))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("a store that is down answered %d", recorder.Code)
	}
	race := racingStore{stepup.NewMemoryStore()}
	raced := stepup.New(stepup.Config{Environment: environment}, race, r.clock, verifier)
	action := secretAction(`{}`)
	c, _ := raced.Challenge(context.Background(), person, action)
	if err := raced.Redeem(context.Background(), c.ID, r.confirm(c, nil), action); !errors.Is(err, stepup.ErrUsed) {
		t.Fatalf("a lost race answered %v", err)
	}
	none := stepup.New(stepup.Config{Environment: environment}, stepup.NewMemoryStore(), r.clock, nil)
	c, _ = none.Challenge(context.Background(), person, action)
	if err := none.Redeem(context.Background(), c.ID, "x", action); !errors.Is(err, stepup.ErrMismatch) {
		t.Fatalf("no verifier answered %v", err)
	}
	nokeys := stepup.SignedConfirmations{Issuer: issuerURL, Name: issuerName}
	if _, err := nokeys.VerifyConfirmation(context.Background(), "x", stepup.Expected{}); err == nil {
		t.Fatal("a verifier without keys passed")
	}
}

func TestDefaultsDigestAndBody(t *testing.T) {
	cfg := stepup.New(stepup.Config{}, stepup.NewMemoryStore(), &clock{}, nil).Config()
	must(t, cfg.IdleWindow == time.Hour && cfg.MaxWindow == 8*time.Hour && cfg.ChallengeTTL == 5*time.Minute &&
		cfg.PasskeyMethods[0] == stepup.MethodPasskey && cfg.PromptPath == stepup.DefaultPromptPath, "defaults: %+v", cfg)
	must(t, len(stepup.Kinds()) == 10 && !stepup.Kind("rename").Valid(), "the closed list is not ten kinds")
	must(t, stepup.BodyHash([]byte(`{"b":1, "a":2}`)) == stepup.BodyHash([]byte(`{"a":2,"b":1}`)),
		"canonical JSON bodies hash apart")
	must(t, stepup.BodyHash([]byte("plain")) != stepup.BodyHash([]byte("plain2")), "plain bodies hash alike")
	a := secretAction("{}")
	must(t, stepup.Digest(a, "e1") != stepup.Digest(a, "e2") && len(stepup.Digest(a, "e1")) == 64,
		"the digest does not bind the environment")
	_, ok := stepup.SignedFrom(context.Background())
	must(t, !ok, "an empty context names a person")
}

func TestExportedRedeemAskAndBound(t *testing.T) {
	r := newRig(t)
	action := secretAction(`{}`)
	c := r.challenge(action)
	record, err := r.gate.Bound(context.Background(), c.ID)
	must(t, err == nil && record.Kind == stepup.KindSecret && record.Confirmation == "", "bound: %+v %v", record, err)
	_, err = r.gate.Bound(context.Background(), "nope")
	must(t, errors.Is(err, stepup.ErrUnknown), "an unknown challenge is bound: %v", err)
	err = r.gate.RedeemFor(context.Background(), "egret#other", c.ID, r.confirm(c, nil), action)
	must(t, errors.Is(err, stepup.ErrMismatch), "another person redeemed: %v", err)
	err = r.gate.RedeemFor(context.Background(), person, c.ID, r.confirm(c, nil), action)
	must(t, err == nil, "the person's redeem was refused: %v", err)
	recorder := httptest.NewRecorder()
	r.gate.Ask(context.Background(), recorder, person, action)
	must(t, recorder.Code == http.StatusUnauthorized, "the ask answered %d", recorder.Code)
	recorder = httptest.NewRecorder()
	stepup.Refuse(recorder, stepup.ErrExpired)
	must(t, recorder.Code == http.StatusGone, "an expired refusal answered %d", recorder.Code)
}

func TestMemoryStorePurges(t *testing.T) {
	store := stepup.NewMemoryStore()
	ctx := context.Background()
	at := time.Unix(1_800_000_000, 0)
	_ = store.SaveChallenge(ctx, stepup.Record{ID: "old", CreatedAt: at, ExpiresAt: at.Add(time.Minute)})
	_ = store.SaveChallenge(ctx, stepup.Record{ID: "new", CreatedAt: at.Add(time.Hour), ExpiresAt: at.Add(2 * time.Hour)})
	if _, err := store.Challenge(ctx, "old"); err == nil {
		t.Fatal("an expired challenge was kept")
	}
}

type brokenBody struct{}

func (brokenBody) Read([]byte) (int, error) { return 0, errors.New("broken") }

func TestUnreadableBody(t *testing.T) {
	r := newRig(t)
	handler := r.gate.Require(stepup.KindDelete, func(*http.Request) string { return "x" })(http.NotFoundHandler())
	request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/", brokenBody{})
	request = request.WithContext(stepup.WithSigned(request.Context(), *r.signed(0)))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("an unreadable body answered %d", recorder.Code)
	}
}
