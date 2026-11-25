package egret_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers/console"
	"github.com/baori-ai/baori/runtime/internal/callers/egret"
	"github.com/baori-ai/baori/runtime/internal/callers/stepup"
	"github.com/baori-ai/baori/runtime/internal/dsse"
)

// @obligation I4-e
// TestJWSStatementIsRefusedWithSignInAgain has Egret answer the exchange with a compact JWS statement, as an Egret not
// yet on DSSE would: the exchange is refused with jws-refused and a sentence telling the person to sign in again, the
// full-page sign-in ends on the plain sign-in-again page with no redirect, a pane sign-in goes back to its card
// unconfirmed and never back to Egret, so there is no loop, and no session is made.
func TestJWSStatementIsRefusedWithSignInAgain(t *testing.T) {
	w := newWorld(t)
	w.egret.jws = true
	started, code := w.attempt(t)
	_, err := w.issuer.Exchange(t.Context(), code, started)
	refusedWith(t, err, egret.CodeJWSRefused)
	var refusal egret.Refusal
	if !errors.As(err, &refusal) || !strings.Contains(refusal.Sentence(), "sign in again") {
		t.Fatalf("the JWS refusal does not tell the person to sign in again: %v", err)
	}
	page := w.signIn(newBrowser(), console.StartPath)
	if !signedInAgain(page) || page.Header().Get("Location") != "" {
		t.Fatalf("a JWS statement did not end on the sign-in-again page: %d %s", page.Code, page.Header().Get("Location"))
	}
	pane := w.signIn(newBrowser(), console.StartPath+"?return=/console/pane")
	location := pane.Header().Get("Location")
	if pane.Code != http.StatusSeeOther || !strings.HasPrefix(location, "/console/pane") {
		t.Fatalf("a JWS statement in the pane was sent to %d %s", pane.Code, location)
	}
	if w.sessionRows() != 0 {
		t.Fatal("a JWS statement made a session")
	}
	if !strings.Contains((egret.Refusal{Code: egret.CodeExpired}).Sentence(), "sign in again") {
		t.Fatal("a refusal does not say what to do next")
	}
}

// @obligation I4-e
// @obligation AC-45
// TestStatementVerifiesAsDSSEWithItsFreshness proves the identity statement verifies only as a DSSE envelope of its
// own payload type, within 60 seconds of skew and a five-minute lifetime, and that the same statement offered again is
// document-replay by its nonce.
func TestStatementVerifiesAsDSSEWithItsFreshness(t *testing.T) {
	w := newWorld(t)
	started, code := w.attempt(t)
	grant := w.egret.codes[code]
	envelope := w.egret.statement(grant)
	if _, err := w.issuer.Verify(envelope, started); err != nil {
		t.Fatalf("a good statement was refused: %v", err)
	}
	_, err := w.issuer.Verify(envelope, started)
	refusedWith(t, err, egret.CodeReplay)
	confirmation := w.egret.sign(dsse.PayloadTypeC9Confirmation, stepup.ConfirmationClaims{}, false)
	_, err = w.issuer.Verify(confirmation, started)
	refusedWith(t, err, egret.CodeSignature)
	cases := []struct {
		name   string
		mutate func(*egret.Statement)
		code   string
	}{
		{"59 s ahead", w.issued(59 * time.Second), ""},
		{"61 s ahead", w.issued(61 * time.Second), egret.CodeExpired},
		{
			"5 min and 1 s", func(s *egret.Statement) { s.ExpiresAt = utc(w.clock.Now().Add(5*time.Minute + time.Second)) },
			egret.CodeExpired,
		},
		{"older sequence", func(s *egret.Statement) { s.Sequence = 1 }, egret.CodeOlder},
	}
	for _, c := range cases {
		w.egret.mutate = c.mutate
		_, err := w.issuer.Verify(w.egret.statement(grant), started)
		if c.code == "" && err != nil {
			t.Fatalf("%s: refused with %v", c.name, err)
		}
		if c.code != "" {
			refusedWith(t, err, c.code)
		}
	}
}

// issued has a statement issued a while from now, living five minutes.
func (w *world) issued(ahead time.Duration) func(*egret.Statement) {
	return func(s *egret.Statement) {
		issued := w.clock.Now().Add(ahead)
		s.IssuedAt, s.ExpiresAt = utc(issued), utc(issued.Add(5*time.Minute))
	}
}

// @obligation I4-e
// @obligation AC-51
// TestEgretConfirmationTakenOnce runs a step-up through Egret: the DSSE confirmation it holds performs the action once,
// the same confirmation submitted again is document-replay, a fresh step-up for the same person still succeeds, and a
// confirmation sent as a compact JWS is refused with jws-refused.
func TestEgretConfirmationTakenOnce(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	action := stepup.Action{Kind: stepup.KindSecret, Target: "K"}
	challenge, _ := w.gate.Challenge(ctx, "egret#user-sara", action)
	w.stepUp(t, challenge)
	if err := w.gate.Redeem(ctx, challenge.ID, "", action); err != nil {
		t.Fatalf("the held DSSE confirmation was refused: %v", err)
	}
	if err := w.gate.Redeem(ctx, challenge.ID, w.egret.confirmed, action); !errors.Is(err, stepup.ErrReplay) {
		t.Fatalf("a double submit answered %v", err)
	}
	fresh, _ := w.gate.Challenge(ctx, "egret#user-sara", action)
	w.stepUp(t, fresh)
	if err := w.gate.Redeem(ctx, fresh.ID, "", action); err != nil {
		t.Fatalf("a fresh step-up for the same person was refused: %v", err)
	}
	old, _ := w.gate.Challenge(ctx, "egret#user-sara", action)
	w.egret.jwsConfirm = true
	w.stepUp(t, old)
	if err := w.gate.Redeem(ctx, old.ID, "", action); !errors.Is(err, stepup.ErrJWSRefused) {
		t.Fatalf("a JWS confirmation answered %v", err)
	}
}
