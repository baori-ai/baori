package connector_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
	"github.com/baori-ai/baori/runtime/internal/memory"
)

const formMedia = "application/x-www-form-urlencoded"

func TestAC4AC6TheSignInReachesTheDeclaredTokenPathWithStatePKCEAndAForm(t *testing.T) {
	h := newHubSpot(t)
	authorize, _ := url.Parse(h.address)
	query := authorize.Query()
	if authorize.Host != "app.hubspot.com" || authorize.Path != "/oauth/authorize" || query.Get("state") == "" ||
		query.Get("code_challenge") == "" || query.Get("code_challenge_method") != "S256" {
		t.Fatalf("the authorize step sent %s", h.address)
	}
	if got := h.oauth.Reached(); !slices.Equal(got, []string{"POST " + hubSpotExchange + " " + formMedia}) {
		t.Fatalf("the code exchange reached %v", got)
	}
	moved := newHubSpotAt(t, "/oauth/2026-03/token")
	if got := moved.oauth.Reached(); len(got) != 1 || !strings.HasPrefix(got[0], "POST /oauth/2026-03/token ") {
		t.Fatalf("a changed token path in the package data did not move the call: %v", got)
	}
}

func TestAC6ACallbackWithAMissingOrMismatchedStateIsRefused(t *testing.T) {
	h := newHubSpot(t)
	for _, state := range []string{"", h.state + "x"} {
		got := h.tokens.Back(context.Background(), url.Values{"code": {"any-code"}, "state": {state}})
		if got.Kind == hsSignedIn {
			t.Errorf("state %q signed in", state)
		}
	}
}

func TestAC7TheRenewalRunsOnExpiresInBeforeTheCallAndKeepsOrStoresTheRefreshToken(t *testing.T) {
	h := newHubSpot(t)
	before := h.tokens.Secrets(hubSpotName, memory.DefaultTenant, hsPerson)
	h.api.Script(vendortest.Answer{Body: contactJSON}, vendortest.Answer{Body: contactJSON})
	if _, err := h.call("get-contact", map[string]any{hsContact: "501"}); err != nil {
		t.Fatal(err)
	}
	if _, refreshes := h.oauth.Counts(); refreshes != 0 {
		t.Fatalf("a fresh token was renewed %d times", refreshes)
	}
	h.now = h.now.Add(31 * time.Minute)
	if _, err := h.call("get-contact", map[string]any{hsContact: "501"}); err != nil {
		t.Fatal(err)
	}
	after := h.tokens.Secrets(hubSpotName, memory.DefaultTenant, hsPerson)
	if _, refreshes := h.oauth.Counts(); refreshes != 1 || after[0] == before[0] || after[1] != before[1] {
		t.Fatalf("the renewal ran %d times, refresh kept %v", refreshes, after[1] == before[1])
	}
	if h.api.Seen()[1].Header.Get("Authorization") != "Bearer "+after[0] {
		t.Fatal("the call after expires_in must carry the renewed token")
	}
	h.oauth.Set(func(s *vendortest.OAuthScript) { s.Rotate = true })
	h.now = h.now.Add(31 * time.Minute)
	h.api.Script(vendortest.Answer{Body: contactJSON})
	if _, err := h.call("get-contact", map[string]any{hsContact: "501"}); err != nil {
		t.Fatal(err)
	}
	if rotated := h.tokens.Secrets(hubSpotName, memory.DefaultTenant, hsPerson); rotated[1] == after[1] {
		t.Fatal("a refresh token the renewal returned was not stored")
	}
}

func TestAC7InvalidGrantNeedsASignInAndTheFailedCallNamesTheSignInAddress(t *testing.T) {
	h := newHubSpot(t)
	h.oauth.Set(func(s *vendortest.OAuthScript) { s.RejectRefresh = true })
	h.now = h.now.Add(31 * time.Minute)
	_, err := h.call("get-contact", map[string]any{hsContact: "501"})
	if err == nil || !strings.Contains(err.Error(), hubSpotGuard+"/sign-in") || len(h.api.Seen()) != 0 {
		t.Fatalf("a refused renewal gave %v", err)
	}
}

func TestAC8WithdrawPostsTheRefreshTokenOnceInAFormAndDropsTheAccessToken(t *testing.T) {
	h := newHubSpot(t)
	refresh := h.tokens.Secrets(hubSpotName, memory.DefaultTenant, hsPerson)[1]
	done, err := h.tokens.Withdraw(context.Background(), hubSpotName, memory.DefaultTenant, hsPerson, "owner")
	if err != nil || done.Revoke != "revoked" || !slices.Equal(h.oauth.Revoked(), []string{refresh}) {
		t.Fatalf("the withdrawal gave %+v %v, revoked %v", done, err, h.oauth.Revoked())
	}
	if got := h.oauth.Reached(); got[len(got)-1] != "POST "+hubSpotRevoke+" "+formMedia {
		t.Fatalf("the revoke reached %v", got)
	}
	if left := h.tokens.Secrets(hubSpotName, memory.DefaultTenant, hsPerson); len(left) != 0 {
		t.Fatalf("the access token was kept: %d secrets", len(left))
	}
}

func TestAC9EachReadAndASearchGoToTheirDeclaredPathWithTheBearer(t *testing.T) {
	h := newHubSpot(t)
	found := `{"total":1,"results":[` + contactJSON + `]}`
	h.api.Script(vendortest.Answer{Body: contactJSON}, vendortest.Answer{Body: `{"id":"801","properties":{}}`},
		vendortest.Answer{Body: found})
	reads := []struct {
		grant string
		input map[string]any
		want  string
	}{
		{"get-contact", map[string]any{hsContact: "501"}, "GET /crm/objects/2026-09/contacts/501"},
		{"get-deal", map[string]any{hsDeal: "801"}, "GET /crm/objects/2026-09/deals/801"},
		{"search-contacts", searchFor("robin.example@example.com", nil), "POST /crm/objects/2026-09/contacts/search"},
	}
	for at, read := range reads {
		if _, err := h.call(read.grant, read.input); err != nil {
			t.Fatalf("%s: %v", read.grant, err)
		}
		seen := h.api.Seen()[at]
		if seen.Method+" "+seen.Path != read.want || seen.Host != hubSpotAPI ||
			seen.Header.Get("Authorization") != "Bearer "+h.access {
			t.Errorf("%s sent %s %s to %s", read.grant, seen.Method, seen.Path, seen.Host)
		}
	}
	var body struct {
		FilterGroups []struct {
			Filters []map[string]any `json:"filters"`
		} `json:"filterGroups"`
		Limit float64 `json:"limit"`
	}
	_ = json.Unmarshal(h.api.Seen()[2].Body, &body)
	filter := body.FilterGroups[0].Filters[0]
	if filter["propertyName"] != "email" || filter["operator"] != "EQ" || body.Limit != 10 {
		t.Fatalf("the search body was %s", h.api.Seen()[2].Body)
	}
}

func TestAC9ARedirectToAnotherHostIsRefused(t *testing.T) {
	h := newHubSpot(t)
	h.api.Script(vendortest.Answer{Status: http.StatusFound, Location: "https://evil.example/crm"})
	if _, err := h.call("get-contact", map[string]any{hsContact: "501"}); err == nil {
		t.Fatal("a redirect was followed")
	}
	if len(h.api.Seen()) != 1 || slices.ContainsFunc(h.api.Dialed(), func(at string) bool {
		return strings.Contains(at, "evil")
	}) {
		t.Fatalf("the guard reached %v", h.api.Dialed())
	}
}
