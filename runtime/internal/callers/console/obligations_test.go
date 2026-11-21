package console

import (
	"net/http"
	"testing"
	"time"
)

// constReader is a random source that yields the same bytes every read, so two sign-ins mint the same state, nonce and
// verifier and the first-use check is what tells them apart.
type constReader struct{}

func (constReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 1
	}
	return len(p), nil
}

// @obligation AC-1
// TestAC1AReplayedIdentityStatementIsRefusedByFirstUse signs in once and then presents the same ID-token nonce a
// second time; the recorded first use refuses the replay with no session.
func TestAC1AReplayedIdentityStatementIsRefusedByFirstUse(t *testing.T) {
	h := newHarness(t)
	h.service.options.Random = constReader{}
	query, cookie := h.started(t, StartPath)
	if session := sessionOf(h.back(query.Get("state"), cookie)); session == nil {
		t.Fatal("the first sign-in gave no session")
	}
	query, cookie = h.started(t, StartPath)
	replay := h.back(query.Get("state"), cookie)
	if replay.Code != http.StatusUnauthorized || sessionOf(replay) != nil {
		t.Fatalf("the replayed statement gave %d with a session", replay.Code)
	}
	if last := h.events[len(h.events)-1]; last.Reason != "replay" {
		t.Fatalf("got %+v, want the replay refused by its reason only", last)
	}
}

// @obligation AC-2
// TestAC2AReplayedCodeIsRefusedByTheSingleUseTake takes the pending flow once on the first callback, so a second
// callback with the same state finds nothing and is refused.
func TestAC2AReplayedCodeIsRefusedByTheSingleUseTake(t *testing.T) {
	h := newHarness(t)
	query, cookie := h.started(t, StartPath)
	if session := sessionOf(h.back(query.Get("state"), cookie)); session == nil {
		t.Fatal("the first callback gave no session")
	}
	replay := h.back(query.Get("state"), cookie)
	if replay.Code != http.StatusUnauthorized || sessionOf(replay) != nil {
		t.Fatalf("the replayed code gave %d with a session", replay.Code)
	}
}

// @obligation AC-7
// TestAC7AHostileCrossSiteRequestIsNotTreatedAsTheConsolesOwn proves a request another site sends is told apart from
// the console's own, so the session gate refuses a change it carries.
func TestAC7AHostileCrossSiteRequestIsNotTreatedAsTheConsolesOwn(t *testing.T) {
	h := newHarness(t)
	request := post(public+"/api/approvals/a-1", nil)
	request.Header.Set("Sec-Fetch-Site", "cross-site")
	request.Header.Set("Origin", "https://evil.example")
	if h.service.SameSite(request) {
		t.Fatal("a cross-site request was taken as the console's own")
	}
}

// @obligation AC-8
// TestAC8AnAttemptStartedInAnotherBrowserIsRefused starts a sign-in in one browser and presents the callback with
// another browser's cookie, so the state does not match the browser that started it and is refused.
func TestAC8AnAttemptStartedInAnotherBrowserIsRefused(t *testing.T) {
	h := newHarness(t)
	query, _ := h.started(t, StartPath)
	other := h.service.cookie(stateCookie, "another-browsers-state", http.SameSiteLaxMode, time.Hour)
	answer := h.back(query.Get("state"), other)
	if answer.Code != http.StatusUnauthorized || sessionOf(answer) != nil {
		t.Fatalf("a callback from another browser gave %d with a session", answer.Code)
	}
}

// @obligation AC-13
// TestAC13AConfirmationReusedForAnotherActionIsRefused finishes a reconfirmation once and replays its callback; the
// single-use take leaves no pending, so the card is told the reconfirmation failed and no session is set.
func TestAC13AConfirmationReusedForAnotherActionIsRefused(t *testing.T) {
	h := newHarness(t)
	query, cookie := h.started(t, StartPath+"?fresh=1&return=%2F%3Frun%3Drun_1")
	if got := h.back(query.Get("state"), cookie); got.Header().Get("Location") != "/?run=run_1&reconfirm=done" {
		t.Fatalf("the first reconfirmation gave %q", got.Header().Get("Location"))
	}
	replay := h.back(query.Get("state"), cookie)
	if replay.Code != http.StatusUnauthorized || sessionOf(replay) != nil {
		t.Fatalf("the reused confirmation gave %d with a session", replay.Code)
	}
}

// @obligation AC-14
// TestAC14AnOldSignInPresentedAsFreshIsRefusedByTheBounds signs in, then reads the session past the idle bound and
// past the absolute bound on the clock seam; neither names the person, so an old sign-in is never taken as fresh.
func TestAC14AnOldSignInPresentedAsFreshIsRefusedByTheBounds(t *testing.T) {
	clock := now
	for name, step := range map[string]time.Duration{"idle": 2 * time.Hour, "absolute": 9 * time.Hour} {
		h := newHarness(t)
		h.service.options.Now = func() time.Time { return clock }
		h.service.options.Console.Idle, h.service.options.Console.Absolute = time.Hour, 8*time.Hour
		query, cookie := h.started(t, StartPath)
		session := sessionOf(h.back(query.Get("state"), cookie))
		request := get(public+"/api/approvals", nil)
		request.AddCookie(session)
		clock = clock.Add(step)
		if _, found := h.service.Session(request); found {
			t.Fatalf("%s: a session past the bound still named its person", name)
		}
		clock = now
	}
}

// @obligation AC-15
// TestAC15APasskeyWithoutUserVerificationFailsTheReconfirmGate runs a high-risk reconfirmation whose ID token carries
// no user verification, so the gate refuses it and the card is told the reconfirmation failed with no session.
func TestAC15APasskeyWithoutUserVerificationFailsTheReconfirmGate(t *testing.T) {
	h := newHarness(t)
	h.idp.amr = nil
	query, cookie := h.started(t, StartPath+"?fresh=1&return=%2Frun")
	answer := h.back(query.Get("state"), cookie)
	if got := answer.Header().Get("Location"); got != "/run?reconfirm=failed" || sessionOf(answer) != nil {
		t.Fatalf("a reconfirmation without user verification gave %q with a session", got)
	}
}
