package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/approvers/approverstest"
	"github.com/baori-ai/baori/runtime/internal/callers/console"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const highRiskPlan = `{"plan":1,"agent":"refund","version":"1.0.0","risk":"high","input":{},"steps":[` +
	`{"id":"approval","kind":"approval","approvers":["support-lead"]}]}`

const sarasPerson = "shop#00u-sara"

// setClock is the engine's injected clock: it reads the time a test sets and never sleeps.
type setClock struct {
	mu sync.Mutex
	at time.Time
}

func (c *setClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at
}

func (*setClock) Sleep(context.Context, time.Duration) error { return nil }

func (c *setClock) set(at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = at
}

type reconfirmSite struct {
	*consoleSite
	live  *engine.Engine
	clock *setClock
	logs  *bytes.Buffer
	runID string
}

// newReconfirmSite is a console site whose engine is live, on an injected clock, holding one high-risk approval.
func newReconfirmSite(t *testing.T) *reconfirmSite {
	t.Helper()
	r := &reconfirmSite{clock: &setClock{at: time.Unix(1793714400, 0)}, logs: &bytes.Buffer{}}
	logger := slog.New(slog.NewTextHandler(r.logs, nil))
	r.consoleSite = newConsoleSite(t, func(o *server.Options) {
		r.live = engine.New(engine.Options{
			Approvers: approverstest.Shop(), Store: o.Store, Worker: workertest.New(), Hub: o.Hub, Clock: r.clock,
			Logger: logger, Mode: engine.ModeLive,
		})
		o.Engine, o.Logger = r.live, logger
	})
	t.Cleanup(r.live.Close)
	var p plan.Plan
	if err := json.Unmarshal([]byte(highRiskPlan), &p); err != nil {
		t.Fatal(err)
	}
	runID, err := r.live.Start(engine.StartRequest{Plan: &p, Input: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	r.live.Wait()
	r.runID = runID
	return r
}

// signInFrom signs in again from a card, fresh, and gives the session and where the callback sent the browser.
func (r *reconfirmSite) signInFrom(back string) (*http.Cookie, string) {
	r.t.Helper()
	started := r.send(http.MethodGet, console.StartPath+"?fresh=1&return="+url.QueryEscape(back), nil)
	closeBody(started)
	location, _ := url.Parse(started.Header.Get("Location"))
	if location.Query().Get("prompt") != "login" {
		r.t.Fatalf("a fresh sign-in did not ask the issuer to sign in again: %s", location)
	}
	r.idp.nonce = location.Query().Get("nonce")
	landed := r.send(http.MethodGet, console.CallbackPath+"?code=planted-code-g3b&state="+location.Query().Get("state"),
		nil, started.Cookies()...)
	closeBody(landed)
	for _, cookie := range landed.Cookies() {
		if cookie.Name == console.SessionCookie && cookie.Value != "" {
			return cookie, landed.Header.Get("Location")
		}
	}
	return nil, landed.Header.Get("Location")
}

func TestTD01M77BT3GQAc29HighRiskApprovalWithoutReconfirmationRefused(t *testing.T) {
	r := newReconfirmSite(t)
	signedIn := time.Unix(1793714000, 0)
	r.idp.authTime = signedIn
	session, _ := r.signInFrom("/?run=" + r.runID)
	same := http.Header{originHeader: {consoleOrigin}}
	r.clock.set(signedIn.Add(5*time.Minute + time.Second))
	status, body := r.answer(session, same, 1)
	if status != http.StatusForbidden || !strings.Contains(body, `"signIn":"/console/sign-in/start?fresh=1"`) {
		t.Fatalf("a sign-in one second past the window: got %d %s", status, body)
	}
	if pending, _ := r.store.PendingApprovals(); len(pending) != 1 || len(pending[0].Answers) != 0 {
		t.Fatalf("a refused answer changed the approval: %+v", pending)
	}
	r.clock.set(signedIn.Add(5 * time.Minute))
	status, body = r.answer(session, same, 1)
	if status != http.StatusOK || !strings.Contains(body, `"person":"`+sarasPerson+`"`) {
		t.Fatalf("a sign-in at the window: got %d %s", status, body)
	}
}

func TestAC30AFreshSignInReturnsToTheSameCardStillPendingWithNothingApplied(t *testing.T) {
	r := newReconfirmSite(t)
	back := "/?run=" + r.runID
	session, landed := r.signInFrom(back)
	if session == nil || landed != back+"&"+console.ReconfirmedWord+"="+console.Reconfirmed {
		t.Fatalf("got %v landing on %q, want a session back on the same card", session, landed)
	}
	pending, err := r.store.PendingApprovals()
	if err != nil || len(pending) != 1 || len(pending[0].Answers) != 0 {
		t.Fatalf("got %+v %v, want the approval still pending with no answer", pending, err)
	}
	r.idp.nonce = "not-the-nonce"
	refused := r.send(http.MethodGet, console.StartPath+"?fresh=1&return="+url.QueryEscape("//evil.example/x"), nil)
	closeBody(refused)
	location, _ := url.Parse(refused.Header.Get("Location"))
	failed := r.send(http.MethodGet, console.CallbackPath+"?error=access_denied&state="+location.Query().Get("state"),
		nil, refused.Cookies()...)
	closeBody(failed)
	if failed.StatusCode != http.StatusUnauthorized {
		t.Errorf("a return path to another site was followed: %d %s", failed.StatusCode, failed.Header.Get("Location"))
	}
}

func TestAC35AndNFR1TheRecordHoldsThePersonSignInTimeAndChannelAndNoSecret(t *testing.T) {
	r := newReconfirmSite(t)
	signedIn := r.clock.Now().Add(-time.Minute)
	r.idp.authTime, r.idp.refresh = signedIn, "planted-refresh-g3b"
	session, _ := r.signInFrom("/?run=" + r.runID)
	approvalID := r.pendingID()
	fresh := r.clock.Now()
	r.clock.set(signedIn.Add(time.Hour))
	_, refusedBody := r.answer(session, http.Header{originHeader: {consoleOrigin}}, 1)
	r.clock.set(fresh)
	status, body := r.answer(session, http.Header{originHeader: {consoleOrigin}}, 1)
	if status != http.StatusOK {
		t.Fatalf("got %d %s", status, body)
	}
	approval, err := r.store.Approval(approvalID)
	if err != nil || len(approval.Answers) != 1 {
		t.Fatalf("got %+v %v", approval, err)
	}
	got := approval.Answers[0]
	if got.Person != sarasPerson || !got.SignedInAt.Equal(signedIn) || got.Via != "console" || got.Unverified {
		t.Errorf("got %+v, want the verified person, the sign-in time used and the console", got)
	}
	r.live.Wait()
	stream, _ := r.store.Events(r.runID, 0)
	seen, _ := json.Marshal(stream)
	record, _ := json.Marshal(approval)
	everything := string(seen) + string(record) + r.logs.String() + body + refusedBody
	if !strings.Contains(string(seen), `"signedInAt":`+jsonNumber(signedIn.UnixMilli())) {
		t.Errorf("approval.answered does not carry the sign-in time: %s", seen)
	}
	r.expectNoSecret(everything)
}

// expectNoSecret fails when a planted sign-in value is missing from the issuer or appears in what was captured.
func (r *reconfirmSite) expectNoSecret(captured string) {
	r.t.Helper()
	for name, planted := range map[string]string{
		"token": r.idp.token, "code": "planted-code-g3b", "verifier": r.idp.verifier, "refresh": "planted-refresh-g3b",
	} {
		if planted == "" || strings.Contains(captured, planted) {
			r.t.Errorf("the %s %q is missing or appears in an event, the record, a log line or an error", name, planted)
		}
	}
}

func jsonNumber(n int64) string {
	data, _ := json.Marshal(n)
	return string(data)
}
