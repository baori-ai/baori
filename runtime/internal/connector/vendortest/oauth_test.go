package vendortest_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
)

const (
	oauthHost     = "https://accounts.vendor.test"
	grantType     = "grant_type"
	byCode        = "authorization_code"
	byRefresh     = "refresh_token"
	annAccount    = "ann"
	accessField   = "access_token"
	codeField     = "code"
	verifierField = "code_verifier"
)

type oauthClient struct {
	t *testing.T
	o *vendortest.OAuth
	c *http.Client
}

func newOAuth(t *testing.T) oauthClient {
	t.Helper()
	o := vendortest.NewOAuth("accounts.vendor.test")
	t.Cleanup(o.Close)
	c := &http.Client{
		Transport:     o.Transport(),
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return oauthClient{t: t, o: o, c: c}
}

func (c oauthClient) code(account, verifier, extra string) url.Values {
	c.t.Helper()
	sum := sha256.Sum256([]byte(verifier))
	query := url.Values{
		"redirect_uri": {"https://guard.example/sign-in/back"}, "state": {"st"}, "account": {account},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"},
		"scope": {"read write"},
	}
	request, _ := http.NewRequestWithContext(context.Background(), http.MethodGet,
		oauthHost+"/authorize?"+query.Encode()+extra, nil)
	response, err := c.c.Do(request)
	if err != nil {
		c.t.Fatal(err)
	}
	_ = response.Body.Close()
	back, _ := url.Parse(response.Header.Get("Location"))
	return back.Query()
}

func (c oauthClient) post(ctx context.Context, path string, form url.Values) (int, map[string]any) {
	c.t.Helper()
	form.Set("client_secret", c.o.Secret)
	request, _ := http.NewRequestWithContext(ctx, http.MethodPost, oauthHost+path, strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := c.c.Do(request)
	if err != nil {
		return 0, nil
	}
	defer func() { _ = response.Body.Close() }()
	var body map[string]any
	_ = json.NewDecoder(response.Body).Decode(&body)
	return response.StatusCode, body
}

func (c oauthClient) call(token, where string) int {
	c.t.Helper()
	request, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, oauthHost+"/events"+where, nil)
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := c.c.Do(request)
	if err != nil {
		c.t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, response.Body)
	_ = response.Body.Close()
	return response.StatusCode
}

func TestAC3TheFixtureExchangesACodeOnceWithItsVerifierAndRefusesAReplay(t *testing.T) {
	c := newOAuth(t)
	back := c.code(annAccount, "verifier", "")
	if back.Get("state") != "st" || back.Get(codeField) == "" {
		t.Fatalf("the redirect gave %v", back)
	}
	form := url.Values{grantType: {byCode}, codeField: {back.Get(codeField)}, verifierField: {"verifier"}}
	status, body := c.post(context.Background(), "/token", form)
	if status != http.StatusOK || body["scope"] != "read write" || body["expires_in"] != nil {
		t.Fatalf("the exchange gave %d %v", status, body)
	}
	if status, body := c.post(context.Background(), "/token", form); status != http.StatusBadRequest ||
		!strings.Contains(body["error_description"].(string), back.Get(codeField)) {
		t.Fatalf("a replayed code gave %d %v", status, body)
	}
	if exchanges, _ := c.o.Counts(); exchanges != 2 {
		t.Fatalf("the fixture counted %d exchanges", exchanges)
	}
}

func TestAC19TheFixtureRefusesAWrongVerifierAndSendsADenialBack(t *testing.T) {
	c := newOAuth(t)
	other := c.code("bob", "right", "")
	form := url.Values{grantType: {byCode}, codeField: {other.Get(codeField)}, verifierField: {"wrong"}}
	if status, _ := c.post(context.Background(), "/token", form); status != http.StatusBadRequest {
		t.Fatalf("a wrong verifier gave %d", status)
	}
	if denied := c.code(annAccount, "v", "&deny=1"); denied.Get("error") != "access_denied" {
		t.Fatalf("a denial gave %v", denied)
	}
}

func TestAC5TheFixtureRefreshesRotatesRejectsAndRecordsTheAccountOfEachCall(t *testing.T) {
	c := newOAuth(t)
	c.o.Set(func(s *vendortest.OAuthScript) { s.ExpiresIn, s.Granted = 60, []string{"read"} })
	back := c.code(annAccount, "v", "")
	_, body := c.post(context.Background(), "/token", url.Values{
		grantType: {byCode}, codeField: {back.Get(codeField)}, verifierField: {"v"},
	})
	if body["scope"] != "read" || body["expires_in"] != 60.0 {
		t.Fatalf("the exchange gave %v", body)
	}
	refresh := body[byRefresh].(string)
	renewed := rotated(t, c, refresh)
	c.o.Set(func(s *vendortest.OAuthScript) { s.RejectRefresh = true })
	status, refused := c.post(context.Background(), "/token", url.Values{grantType: {byRefresh}, byRefresh: {refresh}})
	if status != http.StatusBadRequest || refused["error"] != "invalid_grant" || renewed == "" {
		t.Fatalf("a rejected refresh gave %d %v", status, refused)
	}
	if _, refreshes := c.o.Counts(); refreshes != 2 {
		t.Fatalf("the fixture counted %d refreshes", refreshes)
	}
}

func rotated(t *testing.T, c oauthClient, refresh string) string {
	t.Helper()
	c.o.Set(func(s *vendortest.OAuthScript) { s.Rotate = true })
	_, renewed := c.post(context.Background(), "/token", url.Values{grantType: {byRefresh}, byRefresh: {refresh}})
	if renewed[byRefresh] == refresh || renewed[accessField] == nil {
		t.Fatalf("a rotating refresh gave %v", renewed)
	}
	if c.call(renewed[accessField].(string), "") != http.StatusOK || c.call("", "?access_token=nope") != 401 {
		t.Fatal("the API must answer its own token and refuse another")
	}
	if c.call("", "?access_token="+renewed[accessField].(string)) != http.StatusOK {
		t.Fatal("the API must read a token sent in the query")
	}
	c.o.Set(func(s *vendortest.OAuthScript) { s.Unauthorized = 1 })
	if c.call(renewed[accessField].(string), "") != 401 {
		t.Fatal("a scripted 401 must answer 401")
	}
	if got := c.o.Calls(); !slices.Equal(got, []string{annAccount, "unknown", annAccount, annAccount}) {
		t.Fatalf("the calls were %v", got)
	}
	return renewed[accessField].(string)
}

func TestAC27TheFixtureIsDownSlowHeldOrRefusesAClientAndRecordsRevokes(t *testing.T) {
	c := newOAuth(t)
	if status, _ := c.post(context.Background(), "/revoke", url.Values{"token": {"t1"}}); status != http.StatusOK {
		t.Fatalf("a revoke gave %d", status)
	}
	c.o.Set(func(s *vendortest.OAuthScript) { s.Down, s.RejectCode = true, true })
	if status, _ := c.post(context.Background(), "/revoke", url.Values{"token": {"t2"}}); status != 503 {
		t.Fatalf("a revoke while down gave %d", status)
	}
	if status, _ := c.post(context.Background(), "/token", url.Values{}); status != 503 {
		t.Fatalf("a token request while down gave %d", status)
	}
	c.o.Set(func(s *vendortest.OAuthScript) { s.Down = false })
	if status, _ := c.post(context.Background(), "/token", url.Values{codeField: {"x"}}); status != 400 {
		t.Fatalf("a rejected code gave %d", status)
	}
	if got := c.o.Revoked(); !slices.Equal(got, []string{"t1", "t2"}) {
		t.Fatalf("the revokes were %v", got)
	}
	c.o.Secret = "other"
	if status, _ := c.post(context.Background(), "/token", url.Values{}); status != 400 {
		t.Fatalf("a wrong client gave %d", status)
	}
	request, _ := http.NewRequestWithContext(context.Background(), http.MethodGet,
		oauthHost+"/authorize?redirect_uri=%zz", nil)
	response, err := c.c.Do(request)
	if err != nil || response.StatusCode != 400 {
		t.Fatalf("a bad redirect gave %v", err)
	}
	_ = response.Body.Close()
}

func TestAC24TheFixtureHoldsASlowAnswerUntilTheCallerGivesUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := newOAuth(t)
		hold := make(chan struct{})
		c.o.Set(func(s *vendortest.OAuthScript) { s.Delay, s.Hold = time.Second, hold })
		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()
		if status, _ := c.post(ctx, "/token", url.Values{grantType: {byRefresh}}); status != 0 {
			t.Fatalf("a slow answer reached the caller: %d", status)
		}
		c.o.Set(func(s *vendortest.OAuthScript) { s.Delay = 0 })
		short, stop := context.WithTimeout(context.Background(), time.Second)
		defer stop()
		if status, _ := c.post(short, "/token", url.Values{grantType: {byRefresh}}); status != 0 {
			t.Fatalf("a held answer reached the caller: %d", status)
		}
		close(hold)
		if status, _ := c.post(context.Background(), "/token", url.Values{grantType: {byRefresh}}); status != 400 {
			t.Fatalf("a released refresh of an unknown token gave %d", status)
		}
		c.o.Close()
		synctest.Wait()
	})
}

func (c oauthClient) signedIn() string {
	c.t.Helper()
	back := c.code(annAccount, "verifier", "")
	form := url.Values{grantType: {byCode}, codeField: {back.Get(codeField)}, verifierField: {"verifier"}}
	status, body := c.post(context.Background(), "/token", form)
	if status != http.StatusOK {
		c.t.Fatalf("the exchange gave %d %v", status, body)
	}
	return body[accessField].(string)
}

func (c oauthClient) deleteCurrent(token string) int {
	c.t.Helper()
	request, _ := http.NewRequestWithContext(context.Background(), http.MethodDelete,
		oauthHost+"/api/v2/oauth/tokens/current", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	response, err := c.c.Do(request)
	if err != nil {
		c.t.Fatal(err)
	}
	_ = response.Body.Close()
	return response.StatusCode
}

func TestAC6TheFixtureRefusesATokenRequestWithoutScopeOrWithAScopeItRejectsAndListsEachScope(t *testing.T) {
	c := newOAuth(t)
	c.o.Set(func(s *vendortest.OAuthScript) { s.RequireScope = true })
	form := url.Values{grantType: {byRefresh}, byRefresh: {"none"}}
	if status, body := c.post(context.Background(), "/token", form); body["error"] != "invalid_request" {
		t.Fatalf("a request with no scope gave %d %v", status, body)
	}
	c.o.Set(func(s *vendortest.OAuthScript) { s.InvalidScope = true })
	form.Set("scope", "tickets:read")
	if status, body := c.post(context.Background(), "/token", form); body["error"] != "invalid_scope" {
		t.Fatalf("a rejected scope gave %d %v", status, body)
	}
	if got := c.o.TokenScopes(); !slices.Equal(got, []string{"", "tickets:read"}) {
		t.Fatalf("the fixture listed %q", got)
	}
}

func TestAC11TheFixtureRevokesTheAccessTokenADeleteCarriesOnceAndAnswersDownWhenScripted(t *testing.T) {
	c := newOAuth(t)
	access := c.signedIn()
	if status := c.deleteCurrent(access); status != http.StatusNoContent {
		t.Fatalf("the first revoke gave %d", status)
	}
	if status := c.deleteCurrent(access); status != http.StatusUnauthorized {
		t.Fatalf("a revoked token gave %d", status)
	}
	c.o.Set(func(s *vendortest.OAuthScript) { s.Down = true })
	if status := c.deleteCurrent(access); status != http.StatusServiceUnavailable {
		t.Fatalf("a revoke while down gave %d", status)
	}
	if got := c.o.Revoked(); !slices.Equal(got, []string{access, access, access}) {
		t.Fatalf("the fixture recorded %q", got)
	}
}
