package connector_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
	"github.com/baori-ai/baori/runtime/internal/memory"
)

const supplierCall = "Supplier call"

const rateLimitJSON = `{"error":{"code":403,"errors":[{"reason":"rateLimitExceeded"}]}}`

func eventInput() map[string]any {
	return map[string]any{
		"summary": supplierCall, "start": map[string]any{"dateTime": "2026-11-16T09:00:00Z"},
		"end": map[string]any{"dateTime": "2026-11-16T10:00:00Z"}, "attendees": []any{
			map[string]any{"email": wsRobin},
		},
	}
}

func TestAC8CreateEventInvitesEveryGuestUnderTheOperationsEventIdAndReadsA409AsMade(t *testing.T) {
	w := newWorkspace(t)
	w.api.Script(vendortest.Answer{Status: http.StatusOK, Body: `{"id":"op0a1b2c3d4e5f"}`},
		vendortest.Answer{Status: http.StatusConflict, Body: `{"error":{"code":409,"message":"duplicate"}}`})
	if _, err := w.call(wsAnn, "create-event", eventInput()); err != nil {
		t.Fatal(err)
	}
	again, err := w.call(wsAnn, "create-event", eventInput())
	if err != nil || fmt.Sprint(again) != "map[id:op0a1b2c3d4e5f]" {
		t.Fatalf("a 409 duplicate for the same event id gave %v %v", again, err)
	}
	seen := w.api.Seen()
	query, _ := url.ParseQuery(seen[0].Query)
	var body map[string]any
	_ = json.Unmarshal(seen[0].Body, &body)
	if seen[0].Method != http.MethodPost || seen[0].Host != calendarHost || query.Get("sendUpdates") != "all" ||
		body["id"] != "op0a1b2c3d4e5f" || body["summary"] != supplierCall {
		t.Fatalf("create-event sent %s %s?%s %s", seen[0].Method, seen[0].Path, seen[0].Query, seen[0].Body)
	}
}

func TestAC9APartialGrantRefusesTheWholeSignInAndNamesWhatIsMissing(t *testing.T) {
	w := newWorkspace(t)
	w.oauth.Set(func(s *vendortest.OAuthScript) { s.Granted = []string{wsScopes + "calendar.events"} })
	got := w.signIn("carol", "")
	if got.Kind == hsSignedIn || !slices.Contains(got.Missing, wsScopes+"gmail.readonly") {
		t.Fatalf("a partial grant gave %+v", got)
	}
	if held := w.tokens.Secrets(wsName, memory.DefaultTenant, subjectOf("carol")); len(held) != 0 {
		t.Fatal("a partial grant kept a token")
	}
}

func TestAC9ALapsedSignInMarksOnlyThatPersonAndTheFailedRunNamesTheSignIn(t *testing.T) {
	w := newWorkspace(t)
	w.api.Script(vendortest.Answer{Body: wsNoItems})
	w.oauth.Set(func(s *vendortest.OAuthScript) { s.RejectRefresh = true })
	w.now = w.now.Add(2 * time.Hour)
	_, err := w.call(wsAnn, "list-events", map[string]any{})
	if err == nil || !strings.Contains(err.Error(), "needs ann to sign in") ||
		!strings.Contains(err.Error(), wsGuard+"/sign-in") {
		t.Fatalf("a lapsed sign-in gave %v", err)
	}
	if state := w.tokens.StateOf(wsName, memory.DefaultTenant, subjectOf(wsAnn)); state.State != "needs-sign-in" {
		t.Fatalf("ann's sign-in is %+v", state)
	}
	w.oauth.Set(func(s *vendortest.OAuthScript) { s.RejectRefresh = false })
	if _, err := w.call(wsBob, "list-events", map[string]any{}); err != nil {
		t.Fatalf("bob's connection stopped with ann's: %v", err)
	}
	if state := w.tokens.StateOf(wsName, memory.DefaultTenant, subjectOf(wsBob)); state.State != hsSignedIn {
		t.Fatalf("bob's sign-in is %+v", state)
	}
}

func TestAC10WithdrawPostsTheRefreshTokenOnceFormEncodedToGooglesRevoke(t *testing.T) {
	w := newWorkspace(t)
	refresh := w.tokens.Secrets(wsName, memory.DefaultTenant, subjectOf(wsAnn))[1]
	done, err := w.tokens.Withdraw(context.Background(), wsName, memory.DefaultTenant, subjectOf(wsAnn), "owner")
	if err != nil || done.Revoke != wsRevoked || !slices.Equal(w.oauth.Revoked(), []string{refresh}) {
		t.Fatalf("the withdrawal gave %+v %v, revoked %v", done, err, w.oauth.Revoked())
	}
	if got := w.oauth.Reached(); got[len(got)-1] != "POST /revoke "+formMedia {
		t.Fatalf("the revoke reached %v", got)
	}
	if left := w.tokens.Secrets(wsName, memory.DefaultTenant, subjectOf(wsAnn)); len(left) != 0 {
		t.Fatalf("the stored token was kept: %d secrets", len(left))
	}
	if left := w.tokens.Secrets(wsName, memory.DefaultTenant, subjectOf(wsBob)); len(left) == 0 {
		t.Fatal("bob's sign-in went with ann's")
	}
}

func TestAC11AReadRateLimitedBy403IsRetriedWithBackoff(t *testing.T) {
	w := newWorkspace(t)
	w.api.Script(vendortest.Answer{Status: http.StatusForbidden, Body: rateLimitJSON},
		vendortest.Answer{Body: wsNoItems})
	if _, err := w.call(wsAnn, "list-events", map[string]any{}); err != nil {
		t.Fatal(err)
	}
	if len(w.waits) != 1 || w.waits[0] <= 0 || len(w.api.Seen()) != 2 {
		t.Fatalf("the read waited %v over %d calls", w.waits, len(w.api.Seen()))
	}
}

func TestAC11ASendAnswered429AndAWriteRateLimitedBy403AreNotRetried(t *testing.T) {
	w := newWorkspace(t)
	w.api.Script(vendortest.Answer{Body: profileJSON}, vendortest.Answer{Status: http.StatusTooManyRequests})
	input := map[string]any{"to": []any{wsRobin}, wsSubject: "Hi", bodyField: "b"}
	if _, err := w.call(wsAnn, "send-message", input); err == nil || len(w.api.Seen()) != 2 || len(w.waits) != 0 {
		t.Fatalf("a send answered 429 was retried: %v after %d calls", err, len(w.api.Seen()))
	}
	limited := newWorkspace(t)
	limited.api.Script(vendortest.Answer{Status: http.StatusForbidden, Body: rateLimitJSON})
	if _, err := limited.call(wsAnn, "create-event", eventInput()); err == nil || len(limited.api.Seen()) != 1 {
		t.Fatalf("a write rate limited by 403 was retried: %v", err)
	}
}

func TestAC12NoPlantedKeyOrTokenAppearsInAnErrorALogOrAnEvent(t *testing.T) {
	w := newWorkspace(t)
	w.api.Script(vendortest.Answer{Status: http.StatusUnauthorized, Reflect: true, Body: "refused "})
	_, err := w.call(wsAnn, "list-events", map[string]any{})
	w.api.Script(vendortest.Answer{Status: http.StatusForbidden, Reflect: true, Body: "no profile "})
	_, sendErr := w.call(wsBob, "send-message", map[string]any{
		"to": []any{"a@example.com"}, wsSubject: "s",
		bodyField: "b",
	})
	if err == nil || sendErr == nil {
		t.Fatal("a refused call succeeded")
	}
	said := err.Error() + sendErr.Error() + w.logs.String() + fmt.Sprint(w.events)
	held := append(w.tokens.Secrets(wsName, memory.DefaultTenant, subjectOf(wsAnn)),
		w.tokens.Secrets(wsName, memory.DefaultTenant, subjectOf(wsBob))...)
	for _, value := range append(held, wsClientID, "fixture-client-secret", w.oauth.Canary+"-") {
		if strings.Contains(said, value) {
			t.Errorf("a planted value was said: %q", value)
		}
	}
}
