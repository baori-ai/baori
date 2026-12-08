package egret_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers/console"
	"github.com/baori-ai/baori/runtime/internal/callers/egret"
	"github.com/baori-ai/baori/runtime/internal/callers/stepup"
	"github.com/baori-ai/baori/runtime/internal/cryptojob"
)

func refusedWith(t *testing.T, err error, code string) {
	t.Helper()
	var refusal egret.Refusal
	if !errors.As(err, &refusal) || refusal.Code != code {
		t.Fatalf("refused with %v, want %s", err, code)
	}
}

// @obligation AC-31
func TestAttackReplayedStatement(t *testing.T) {
	w := newWorld(t)
	if answer := w.signIn(newBrowser(), console.StartPath); answer.Code != http.StatusSeeOther {
		t.Fatalf("the first sign-in answered %d", answer.Code)
	}
	w.egret.replay = w.egret.last
	if answer := w.signIn(newBrowser(), console.StartPath); !signedInAgain(answer) {
		t.Fatalf("a replayed statement answered %d", answer.Code)
	}
	if w.sessionRows() != 1 {
		t.Fatalf("a replayed statement made a session: %d rows", w.sessionRows())
	}
}

// @obligation AC-31
func TestAttackReplayedCode(t *testing.T) {
	w := newWorld(t)
	started, code := w.attempt(t)
	if _, err := w.issuer.Exchange(t.Context(), code, started); err != nil {
		t.Fatal(err)
	}
	_, err := w.issuer.Exchange(t.Context(), code, started)
	refusedWith(t, err, egret.CodeExchange)
}

// @obligation AC-31
func TestAttackExpiredStatement(t *testing.T) {
	w := newWorld(t)
	w.egret.mutate = func(s *egret.Statement) {
		issued := w.clock.Now().Add(-15 * time.Minute)
		s.IssuedAt, s.ExpiresAt = utc(issued), utc(issued.Add(5*time.Minute))
	}
	started, code := w.attempt(t)
	_, err := w.issuer.Exchange(t.Context(), code, started)
	refusedWith(t, err, egret.CodeExpired)
	long := newWorld(t)
	long.egret.mutate = func(s *egret.Statement) { s.ExpiresAt = utc(long.clock.Now().Add(time.Hour)) }
	started, code = long.attempt(t)
	_, err = long.issuer.Exchange(t.Context(), code, started)
	refusedWith(t, err, egret.CodeExpired)
}

// @obligation AC-31
func TestAttackOtherEnvironment(t *testing.T) {
	w := newWorld(t)
	w.egret.mutate = func(s *egret.Statement) { s.Audience = "env-acme-staging" }
	started, code := w.attempt(t)
	_, err := w.issuer.Exchange(t.Context(), code, started)
	refusedWith(t, err, egret.CodeWrongAudience)
}

// @obligation AC-31
func TestAttackOtherCompany(t *testing.T) {
	w := newWorld(t)
	w.egret.mutate = otherCompany
	started, code := w.attempt(t)
	_, err := w.issuer.Exchange(t.Context(), code, started)
	refusedWith(t, err, egret.CodeWrongCompany)
}

// @obligation AC-31
func TestAttackHostileScriptReadingPaneContent(t *testing.T) {
	w := newWorld(t)
	b := newBrowser()
	location := w.start(b, console.StartPath+"?return=/console/pane")
	for name, values := range location.Query() {
		for _, value := range values {
			if strings.Contains(value, "secret") || name == "code_verifier" {
				t.Fatalf("the address Egret's page sees carries %s", name)
			}
		}
	}
	w.callback(b, w.egret.authorise(location), location.Query().Get("state"))
	for _, cookie := range b.cookies {
		if !cookie.HttpOnly || !cookie.Secure || !cookie.Partitioned {
			t.Fatalf("a cookie a page script could read or another site share: %+v", cookie)
		}
	}
}

// @obligation AC-31
func TestAttackHostileScriptObtainingSession(t *testing.T) {
	w := newWorld(t)
	victim := newBrowser()
	location := w.start(victim, console.StartPath)
	code := w.egret.authorise(location)
	thief := newBrowser()
	if answer := w.callback(thief, code, location.Query().Get("state")); !signedInAgain(answer) {
		t.Fatalf("a stolen code and state finished in the thief's browser: %d", answer.Code)
	}
	unsigned := egret.New(egret.Options{Console: consoleConfig(), Keys: w.egret.keys, Network: w.egret, Now: w.clock.Now})
	started, stolen := w.attempt(t)
	_, err := unsigned.Exchange(t.Context(), stolen, started)
	refusedWith(t, err, egret.CodeExchange)
	other, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	forged := egret.New(egret.Options{
		Console: consoleConfig(), Keys: w.egret.keys, Key: cryptojob.FromECDSA(other, ""), Network: w.egret, Now: w.clock.Now,
	})
	_, err = forged.Exchange(t.Context(), stolen, started)
	refusedWith(t, err, egret.CodeExchange)
	if w.sessionRows() != 0 {
		t.Fatal("a hostile script obtained a session")
	}
}

// @obligation AC-31
func TestAttackAttemptStartedInAnotherBrowser(t *testing.T) {
	w := newWorld(t)
	attacker := newBrowser()
	location := w.start(attacker, console.StartPath)
	code := w.egret.authorise(location)
	victim := newBrowser()
	if answer := w.callback(victim, code, location.Query().Get("state")); !signedInAgain(answer) {
		t.Fatalf("the victim's browser finished the attacker's attempt: %d", answer.Code)
	}
	if victim.cookies[console.SessionCookie] != nil || w.sessionRows() != 0 {
		t.Fatal("an attempt started in another browser made a session")
	}
}

// stepUp runs a step-up sign-in for a challenge through Egret in one browser and says how it ended.
func (w *world) stepUp(t *testing.T, challenge stepup.Challenge) string {
	t.Helper()
	b := newBrowser()
	location := w.start(b, console.StartPath+"?challenge="+challenge.ID+"&return=/console/secrets")
	if location.Query().Get("challenge") != challenge.ID || location.Query().Get("prompt") != "login" {
		t.Fatalf("the step-up start sent %v", location.Query())
	}
	answer := w.callback(b, w.egret.authorise(location), location.Query().Get("state"))
	return answer.Header().Get("Location")
}

// @obligation AC-31
func TestAttackConfirmationReusedForAnotherAction(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	action := stepup.Action{Kind: stepup.KindSecret, Target: "STRIPE_KEY", BodyHash: stepup.BodyHash([]byte(`{"v":1}`))}
	challenge, err := w.gate.Challenge(ctx, "egret#user-sara", action)
	if err != nil {
		t.Fatal(err)
	}
	back := w.stepUp(t, challenge)
	if back != "/console/secrets?reconfirm=done&challenge="+url.QueryEscape(challenge.ID) {
		t.Fatalf("the step-up returned to %q", back)
	}
	other := stepup.Action{Kind: stepup.KindDelete, Target: "STRIPE_KEY", BodyHash: action.BodyHash}
	if err := w.gate.Redeem(ctx, challenge.ID, "", other); !errors.Is(err, stepup.ErrMismatch) {
		t.Fatalf("the confirmation was taken for another action: %v", err)
	}
	if err := w.gate.Redeem(ctx, challenge.ID, "", action); err != nil {
		t.Fatalf("the bound action was refused: %v", err)
	}
	if err := w.gate.Redeem(ctx, challenge.ID, "", action); !errors.Is(err, stepup.ErrUsed) {
		t.Fatalf("the confirmation was taken twice: %v", err)
	}
}

// @obligation AC-31
func TestAttackOldSignInAsFresh(t *testing.T) {
	w := newWorld(t)
	w.egret.mutate = func(s *egret.Statement) { s.AuthTime = w.clock.Now().Add(-9 * time.Hour).Unix() }
	started, code := w.attempt(t)
	person, err := w.issuer.Exchange(t.Context(), code, started)
	if err != nil {
		t.Fatal(err)
	}
	signed := stepup.Signed{Person: person.Name(), AuthTime: person.AuthTime, AMR: person.AMR, LastActive: w.clock.Now()}
	if w.gate.Judge(signed) != stepup.VerdictSignIn {
		t.Fatal("a 9 hour old sign-in was judged fresh")
	}
	action := stepup.Action{Kind: stepup.KindSecret, Target: "K"}
	challenge, _ := w.gate.Challenge(context.Background(), person.Name(), action)
	w.egret.confirm = func(c *stepup.ConfirmationClaims) { c.AuthTime = w.clock.Now().Add(-9 * time.Hour).Unix() }
	w.stepUp(t, challenge)
	if err := w.gate.Redeem(context.Background(), challenge.ID, "", action); !errors.Is(err, stepup.ErrMismatch) {
		t.Fatalf("an old sign-in stood in for a fresh confirmation: %v", err)
	}
}

func utc(at time.Time) string {
	return at.UTC().Format(time.RFC3339)
}
