package connector_test

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
	"github.com/baori-ai/baori/runtime/internal/memory"
)

func TestAC27A429WaitsAsToldAndStopsAfterTheBoundedRetriesWithAClearError(t *testing.T) {
	z := newZendesk(t)
	busy := vendortest.Answer{Status: http.StatusTooManyRequests, Header: map[string]string{retryHeader: "7"}}
	z.api.Script(busy, vendortest.Answer{Body: ticketJSON})
	if _, err := z.call("get-ticket", map[string]any{ticketIDField: float64(1)}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(z.waits, []time.Duration{7 * time.Second}) {
		t.Fatalf("the guard waited %v", z.waits)
	}
	z.api.Script(busy, busy, busy, busy, busy, busy, busy, busy)
	_, err := z.call("update-status", map[string]any{
		ticketIDField: float64(1), ticketField: map[string]any{statusField: openStatus},
	})
	sent := len(z.api.Seen()) - 2
	if err == nil || !strings.Contains(err.Error(), "rate limited") || sent < 1 || sent > 4 {
		t.Fatalf("the per-ticket limit gave %v after %d requests", err, sent)
	}
}

func TestAC28ARedirectOrANextPageLinkToAnotherHostIsNeverFollowed(t *testing.T) {
	z := newZendesk(t)
	z.api.Script(vendortest.Answer{Status: http.StatusFound, Location: "https://evil.example/api/v2/tickets/1"})
	if _, err := z.call("get-ticket", map[string]any{ticketIDField: float64(1)}); err == nil {
		t.Fatal("a redirect to another host was followed")
	}
	elsewhere := `{"results":[],"count":200,"next_page":"https://evil.example/api/v2/search?page=2"}`
	z.api.Script(vendortest.Answer{Body: elsewhere})
	if _, err := z.call("search-tickets", map[string]any{}); err != nil {
		t.Fatal(err)
	}
	for _, seen := range z.api.Seen() {
		if seen.Host != zendeskSite {
			t.Fatalf("a request reached %s", seen.Host)
		}
	}
	if len(z.api.Seen()) != 2 {
		t.Fatalf("want two requests on the account's host, got %d", len(z.api.Seen()))
	}
}

func TestAC9AC31ARefreshRotatesAndNoTokenSecretCodeOrStateReachesALogAnEventOrAnError(t *testing.T) {
	z := newZendesk(t)
	before := z.tokens.Secrets(zendeskName, memory.DefaultTenant, "ann")
	z.api.Script(vendortest.Answer{Status: http.StatusUnauthorized, Body: `{"error":"invalid_token"}`},
		vendortest.Answer{Body: ticketJSON})
	if _, err := z.call("get-ticket", map[string]any{ticketIDField: float64(1)}); err != nil {
		t.Fatal(err)
	}
	after := z.tokens.Secrets(zendeskName, memory.DefaultTenant, "ann")
	if after[0] == before[0] || after[1] == before[1] {
		t.Fatal("a renewal must rotate both tokens")
	}
	if z.api.Seen()[1].Header.Get("Authorization") != "Bearer "+after[0] {
		t.Fatal("the call after the renewal must carry the new access token")
	}
	z.oauth.Set(func(s *vendortest.OAuthScript) { s.InvalidScope = true })
	z.api.Script(vendortest.Answer{Status: http.StatusUnauthorized, Body: `{"error":"invalid_token"}`})
	_, err := z.call("get-ticket", map[string]any{ticketIDField: float64(1)})
	if err == nil {
		t.Fatal("a refused renewal must fail the call")
	}
	recorded, _ := json.Marshal(z.events)
	if !strings.Contains(string(recorded), "refresh-refused") || z.code == "" || z.state == "" {
		t.Fatalf("the run recorded %s with code %q and state %q", recorded, z.code, z.state)
	}
	noneIn(t, err.Error()+z.logs.String()+string(recorded),
		append(append(before, after...), zendeskSecret, z.code, z.state, "canary"))
}

func TestAC35ALapsedSignInNamesTheSignInAddressAndNoRawVendorError(t *testing.T) {
	z := newZendesk(t)
	z.oauth.Set(func(s *vendortest.OAuthScript) { s.RejectRefresh = true })
	z.api.Script(vendortest.Answer{Status: http.StatusUnauthorized, Body: `{"error":"invalid_token","x":"vendor-words"}`})
	_, err := z.call("get-ticket", map[string]any{ticketIDField: float64(1)})
	if err == nil || !strings.Contains(err.Error(), zendeskGuard+"/sign-in") ||
		strings.Contains(err.Error(), "vendor-words") {
		t.Fatalf("a lapsed sign-in gave %v", err)
	}
	if _, again := z.call("add-comment", map[string]any{
		ticketIDField: float64(1), ticketField: map[string]any{commentField: map[string]any{bodyField: "x"}},
	}); again == nil || !strings.Contains(again.Error(), zendeskGuard+"/sign-in") || len(z.api.Seen()) != 1 {
		t.Fatalf("the next call gave %v", again)
	}
}

func TestAC11AC12WithdrawingCallsZendesksRevokeAndTheNextCallAsksForASignIn(t *testing.T) {
	z := newZendesk(t)
	done, err := z.tokens.Withdraw(context.Background(), zendeskName, memory.DefaultTenant, "ann", "owner")
	if err != nil || done.Revoke != "revoked" || !slices.Equal(z.oauth.Revoked(), []string{z.access}) {
		t.Fatalf("the withdrawal gave %+v %v", done, err)
	}
	_, err = z.call("get-ticket", map[string]any{ticketIDField: float64(1)})
	if err == nil || !strings.Contains(err.Error(), zendeskGuard+"/sign-in") || len(z.api.Seen()) != 0 {
		t.Fatalf("a call after the withdrawal gave %v", err)
	}
}

func noneIn(t *testing.T, said string, secrets []string) {
	t.Helper()
	for _, secret := range secrets {
		if strings.Contains(said, secret) {
			t.Fatalf("a token, secret, code or state reached a log, an event or an error: %s", said)
		}
	}
}
