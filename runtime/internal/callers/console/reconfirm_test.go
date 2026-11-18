package console

import (
	"net/http"
	"testing"
	"time"
)

func TestAC30AFreshSignInFromACardReturnsToItSaidDone(t *testing.T) {
	h := newHarness(t)
	query, cookie := h.started(t, StartPath+"?fresh=1&return=%2F%3Frun%3Drun_1")
	if query.Get("prompt") != "login" || query.Get("max_age") != "0" {
		t.Fatalf("got %v, want the issuer asked to sign in again", query)
	}
	answer := h.back(query.Get("state"), cookie)
	if got := answer.Header().Get("Location"); answer.Code != http.StatusSeeOther || got != "/?run=run_1&reconfirm=done" ||
		sessionOf(answer) == nil {
		t.Errorf("got %d %q, want a session and the same card", answer.Code, got)
	}
	if h.service.Window() != 5*time.Minute {
		t.Errorf("got %v, want the default window", h.service.Window())
	}
}

func TestAC31AFailedOrCancelledFreshSignInReturnsToTheCardSaidFailed(t *testing.T) {
	h := newHarness(t)
	query, cookie := h.started(t, StartPath+"?fresh=1&return=%2Frun")
	h.idp.challenge = "another"
	answer := h.back(query.Get("state"), cookie)
	if got := answer.Header().Get("Location"); answer.Code != http.StatusSeeOther || got != "/run?reconfirm=failed" ||
		sessionOf(answer) != nil {
		t.Errorf("got %d %q, want no session and the card told it failed", answer.Code, got)
	}
	if last := h.events[len(h.events)-1]; last.Kind != "refused" || last.Reason != "exchange" {
		t.Errorf("got %+v, want the refusal recorded by its reason only", last)
	}
}

func TestAC30AReturnPathToAnotherSiteIsNeverFollowed(t *testing.T) {
	for _, path := range []string{"//evil.example/x", "https://evil.example/", "/\\evil.example", "run", "%zz", ""} {
		if got := backTo(path); got != "" {
			t.Errorf("%q: got %q, want no return path", path, got)
		}
	}
	if got := backTo("/?run=run_1"); got != "/?run=run_1" {
		t.Errorf("got %q, want the path kept", got)
	}
}
