package egret_test

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers/console"
	"github.com/baori-ai/baori/runtime/internal/callers/egret"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// @obligation AC-21
func TestEgretSignInFlowAndExits(t *testing.T) {
	w := newWorld(t)
	b := newBrowser()
	answer := w.signIn(b, console.StartPath+"?return=/console/pane")
	if answer.Code != http.StatusSeeOther || answer.Header().Get("Location") != "/console/pane?reconfirm=done" {
		t.Fatalf("the pane sign-in answered %d %s", answer.Code, answer.Header().Get("Location"))
	}
	if w.sessionRows() != 1 {
		t.Fatalf("want one session row in the run DB, got %d", w.sessionRows())
	}
	if session := b.cookies[console.SessionCookie]; !paneCookie(session) {
		t.Fatalf("the pane session cookie is %+v", session)
	}
	full := w.signIn(newBrowser(), console.StartPath)
	if full.Code != http.StatusSeeOther || full.Header().Get("Location") != "/" {
		t.Fatalf("the full page sign-in answered %d %s", full.Code, full.Header().Get("Location"))
	}
	signInExitsEndOnSignInAgain(t)
}

// signInExitsEndOnSignInAgain proves wrong audience, expired code and reused code each end on the sign-in-again
// screen and make no session.
func signInExitsEndOnSignInAgain(t *testing.T) {
	t.Helper()
	wrong := newWorld(t)
	wrong.egret.mutate = func(s *egret.Statement) { s.Audience = "env-other" }
	expired := newWorld(t)
	reused := newWorld(t)
	rb := newBrowser()
	location := reused.start(rb, console.StartPath)
	code := reused.egret.authorise(location)
	reused.callback(rb, code, location.Query().Get("state"))
	again := reused.start(rb, console.StartPath)
	cases := map[string]func() bool{
		"wrong audience": func() bool { return signedInAgain(wrong.signIn(newBrowser(), console.StartPath)) },
		"expired code": func() bool {
			eb := newBrowser()
			at := expired.start(eb, console.StartPath)
			grant := expired.egret.authorise(at)
			expired.clock.now = expired.clock.now.Add(11 * time.Minute)
			return signedInAgain(expired.callback(eb, grant, at.Query().Get("state")))
		},
		"reused code": func() bool { return signedInAgain(reused.callback(rb, code, again.Query().Get("state"))) },
	}
	for name, ends := range cases {
		if !ends() {
			t.Fatalf("%s did not end on the sign-in-again screen", name)
		}
	}
	if wrong.sessionRows() != 0 || expired.sessionRows() != 0 {
		t.Fatal("a refused sign-in made a session")
	}
}

// @obligation AC-22
func TestExchangeRefusals(t *testing.T) {
	cases := map[string]func(*world, *store.ConsolePending){
		"second exchange": nil,
		"no verifier":     func(_ *world, p *store.ConsolePending) { p.Verifier = "" },
		"wrong secret":    func(_ *world, p *store.ConsolePending) { p.Verifier = "guessed-attempt-secret" },
		"other issuer":    func(w *world, _ *store.ConsolePending) { w.egret.mutate = otherIssuer },
		"other company":   func(w *world, _ *store.ConsolePending) { w.egret.mutate = otherCompany },
	}
	for name, change := range cases {
		w := newWorld(t)
		started, code := w.attempt(t)
		if change == nil {
			if _, err := w.issuer.Exchange(t.Context(), code, started); err != nil {
				t.Fatalf("the first exchange was refused: %v", err)
			}
		} else {
			change(w, &started)
		}
		if _, err := w.issuer.Exchange(t.Context(), code, started); err == nil {
			t.Fatalf("%s: the exchange was taken", name)
		}
		if w.sessionRows() != 0 {
			t.Fatalf("%s: a session was made", name)
		}
	}
}

func otherIssuer(s *egret.Statement)  { s.Issuer = "https://evil.example" }
func otherCompany(s *egret.Statement) { s.Company = "co-other" }

// @obligation AC-23
func TestStatementAudienceAndSnapshot(t *testing.T) {
	cases := map[string]struct {
		mutate func(*egret.Statement)
		code   string
	}{
		"other environment": {func(s *egret.Statement) { s.Audience = "env-other" }, egret.CodeWrongAudience},
		"older than own":    {func(s *egret.Statement) { s.SnapshotVersion = "4" }, egret.CodeStaleSnapshot},
		"not a version":     {func(s *egret.Statement) { s.SnapshotVersion = "v" }, egret.CodeStaleSnapshot},
	}
	for name, c := range cases {
		w := newWorld(t)
		w.egret.mutate = c.mutate
		if code := w.refusalOf(t); code != c.code {
			t.Fatalf("%s: refused with %q, want %q", name, code, c.code)
		}
	}
	w := newWorld(t)
	w.egret.snapshot = "9"
	if code := w.refusalOf(t); code != "" {
		t.Fatalf("a newer snapshot was refused: %s", code)
	}
	w.egret.snapshot = "8"
	if code := w.refusalOf(t); code != egret.CodeStaleSnapshot {
		t.Fatalf("a snapshot older than the last seen was refused with %q", code)
	}
}

// refusalOf runs one sign-in through the exchanger and gives its refusal code, or nothing when it was taken.
func (w *world) refusalOf(t *testing.T) string {
	t.Helper()
	started, code := w.attempt(t)
	_, err := w.issuer.Exchange(t.Context(), code, started)
	var refusal egret.Refusal
	if errors.As(err, &refusal) {
		return refusal.Code
	}
	if err != nil {
		t.Fatal(err)
	}
	return ""
}

// paneCookie says a cookie is one only the runtime's own pages under Egret's top-level site can use.
func paneCookie(c *http.Cookie) bool {
	return c != nil && c.Partitioned && c.Secure && c.HttpOnly && c.SameSite == http.SameSiteNoneMode
}
