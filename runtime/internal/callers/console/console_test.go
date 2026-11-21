package console

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers"
	"github.com/baori-ai/baori/runtime/internal/signin"
	"github.com/baori-ai/baori/runtime/internal/signing"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

const (
	public    = "https://guard.shop.example"
	issuerURL = "https://login.shop.example"
	clientID  = "console-client"
	code      = "planted-authorization-code"
	shopName  = "shop"
	secret    = "planted-client-secret"
)

var now = time.Unix(1_800_000_000, 0) //nolint:gochecknoglobals // one fixed instant every case reads

// idp plays the issuer's token endpoint: it takes a code only with the verifier whose challenge the sign-in sent, and
// gives an ID token with the nonce it is told to.
type idp struct {
	key         *ecdsa.PrivateKey
	challenge   string
	nonce       string
	environment string
	company     string
	amr         []string
	forms       []url.Values
}

func (p *idp) RoundTrip(request *http.Request) (*http.Response, error) {
	_ = request.ParseForm()
	p.forms = append(p.forms, request.PostForm)
	status, body := http.StatusBadRequest, `{"error":"invalid_grant"}`
	if request.PostForm.Get("code") == code && signin.Challenge(request.PostForm.Get("code_verifier")) == p.challenge &&
		request.PostForm.Get("redirect_uri") == public+CallbackPath {
		token, _ := signing.SignJWT(p.key, "k", map[string]any{
			"iss": issuerURL, "aud": clientID, "sub": "00u-sara", "nonce": p.nonce, "exp": now.Add(time.Hour).Unix(),
			"auth_time": now.Unix(), "environment": p.environment, "company": p.company, "amr": p.amr,
		})
		status, body = http.StatusOK, fmt.Sprintf(`{"id_token":%q,"refresh_token":"planted-refresh"}`, token)
	}
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Request: request}, nil
}

type harness struct {
	service  *Service
	idp      *idp
	sessions store.ConsoleSessions
	events   []Event
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{
		idp: &idp{key: key, amr: []string{"uv"}, environment: "prod", company: "acme"}, sessions: memory.NewConsole(),
	}
	issuer := callers.Issuer{Name: shopName, URL: issuerURL, Person: "sub", Kinds: []string{"user"}}
	verifier := &callers.Verifier{Issuers: []callers.Issuer{issuer}, Keys: func(string) signing.KeyLookup {
		return func(string) (signing.JWK, error) { return signing.JWK{Public: key.Public()}, nil }
	}}
	h.service = New(Options{
		Console: callers.Console{
			Issuer: issuer, ClientID: clientID, ClientSecret: secret,
			Authorize: issuerURL + "/authorize?tenant=shop", Token: issuerURL + "/token",
			Environment: "prod", Company: "acme", Idle: time.Hour, Absolute: 8 * time.Hour,
		},
		Verifier: verifier, Sessions: h.sessions, Public: public, Network: h.idp,
		Now: func() time.Time { return now }, Random: rand.Reader,
		Record: func(e Event) { h.events = append(h.events, e) },
	})
	return h
}

// started begins a sign-in and gives the issuer address it sends the browser to and the state cookie.
func (h *harness) started(t *testing.T, path string) (url.Values, *http.Cookie) {
	t.Helper()
	answer := httptest.NewRecorder()
	h.service.Handler().ServeHTTP(answer, get(public+path, nil))
	location, err := url.Parse(answer.Header().Get("Location"))
	if err != nil || answer.Code != http.StatusFound {
		t.Fatalf("got %d %v", answer.Code, err)
	}
	h.idp.challenge, h.idp.nonce = location.Query().Get("code_challenge"), location.Query().Get("nonce")
	return location.Query(), answer.Result().Cookies()[0]
}

func (h *harness) back(state string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	request := get(public+CallbackPath+"?code="+code+"&state="+state, nil)
	for _, cookie := range cookies {
		request.AddCookie(cookie)
	}
	answer := httptest.NewRecorder()
	h.service.Handler().ServeHTTP(answer, request)
	return answer
}

func get(target string, _ any) *http.Request {
	return httptest.NewRequestWithContext(context.Background(), http.MethodGet, target, nil)
}

func post(target string, _ any) *http.Request {
	return httptest.NewRequestWithContext(context.Background(), http.MethodPost, target, nil)
}

func sessionOf(answer *httptest.ResponseRecorder) *http.Cookie {
	for _, cookie := range answer.Result().Cookies() {
		if cookie.Name == SessionCookie {
			return cookie
		}
	}
	return nil
}

func TestAC26ASignInStartsWithStateNonceAndAnS256ChallengeOnly(t *testing.T) {
	h := newHarness(t)
	query, cookie := h.started(t, StartPath+"?fresh=1")
	if query.Get("state") == "" || query.Get("nonce") == "" || query.Get("code_challenge") == "" {
		t.Errorf("got %v, want a state, a nonce and a challenge", query)
	}
	got := strings.Join([]string{
		query.Get("code_challenge_method"), query.Get("redirect_uri"), query.Get("tenant"), query.Get("prompt"),
		query.Get("response_type"),
	}, " ")
	if want := "S256 " + public + CallbackPath + " shop login code"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if cookie.Value != query.Get("state") || !cookie.HttpOnly || !cookie.Secure {
		t.Errorf("got the state cookie %+v", cookie)
	}
}

func strict(t *testing.T, code int, session *http.Cookie) {
	t.Helper()
	if code != http.StatusSeeOther || session == nil || !session.HttpOnly || !session.Secure ||
		session.SameSite != http.SameSiteStrictMode {
		t.Fatalf("got %d with %+v", code, session)
	}
}

func TestAC26OnSuccessTheSessionIsRenewedWithAStrictCookie(t *testing.T) {
	h := newHarness(t)
	query, cookie := h.started(t, StartPath)
	first := h.back(query.Get("state"), cookie)
	session := sessionOf(first)
	strict(t, first.Code, session)
	request := get(public+"/api/approvals", nil)
	request.AddCookie(session)
	person, found := h.service.Session(request)
	if !found || person.Name() != "shop#00u-sara" || !person.AuthTime.Equal(now) {
		t.Fatalf("got %+v %v", person, found)
	}
	query, cookie = h.started(t, StartPath)
	renewed := sessionOf(h.back(query.Get("state"), cookie, session))
	if renewed == nil || renewed.Value == session.Value {
		t.Fatal("the session was not renewed")
	}
	if _, found := h.service.Session(request); found {
		t.Error("the session held before signing in again still answers")
	}
	if form := h.idp.forms[0]; form.Get("client_secret") != secret || form.Get("grant_type") == "" {
		t.Errorf("got the exchange %v", form)
	}
}

func refusals() map[string]func(*testing.T, *harness) *httptest.ResponseRecorder {
	return map[string]func(*testing.T, *harness) *httptest.ResponseRecorder{
		"state differs": func(t *testing.T, h *harness) *httptest.ResponseRecorder {
			t.Helper()
			_, cookie := h.started(t, StartPath)
			return h.back("another-state", cookie)
		},
		"no state cookie": func(t *testing.T, h *harness) *httptest.ResponseRecorder {
			t.Helper()
			query, _ := h.started(t, StartPath)
			return h.back(query.Get("state"))
		},
		"nonce differs": func(t *testing.T, h *harness) *httptest.ResponseRecorder {
			t.Helper()
			query, cookie := h.started(t, StartPath)
			h.idp.nonce = "another-nonce"
			return h.back(query.Get("state"), cookie)
		},
		"used twice": func(t *testing.T, h *harness) *httptest.ResponseRecorder {
			t.Helper()
			query, cookie := h.started(t, StartPath)
			h.back(query.Get("state"), cookie)
			return h.back(query.Get("state"), cookie)
		},
	}
}

func refusalsAtExchange() map[string]func(*testing.T, *harness) *httptest.ResponseRecorder {
	return map[string]func(*testing.T, *harness) *httptest.ResponseRecorder{
		"verifier missing": func(t *testing.T, h *harness) *httptest.ResponseRecorder {
			t.Helper()
			query, cookie := h.started(t, StartPath)
			_ = h.sessions.SaveConsolePending(store.ConsolePending{
				Digest: digest(query.Get("state")), Nonce: query.Get("nonce"), Verifier: "",
				Redirect: h.service.Redirect(), ExpiresAt: now.Add(time.Hour),
			})
			return h.back(query.Get("state"), cookie)
		},
		"verifier not the challenge's": func(t *testing.T, h *harness) *httptest.ResponseRecorder {
			t.Helper()
			query, cookie := h.started(t, StartPath)
			h.idp.challenge = "another-challenge"
			return h.back(query.Get("state"), cookie)
		},
		"redirect differs": func(t *testing.T, h *harness) *httptest.ResponseRecorder {
			t.Helper()
			query, cookie := h.started(t, StartPath)
			request := httptest.NewRequestWithContext(context.Background(), http.MethodGet,
				"https://evil.example"+CallbackPath+"?code="+code+"&state="+query.Get("state"), nil)
			request.AddCookie(cookie)
			answer := httptest.NewRecorder()
			h.service.Handler().ServeHTTP(answer, request)
			return answer
		},
		"no code": func(t *testing.T, h *harness) *httptest.ResponseRecorder {
			t.Helper()
			query, cookie := h.started(t, StartPath)
			request := get(public+CallbackPath+"?state="+query.Get("state"), nil)
			request.AddCookie(cookie)
			answer := httptest.NewRecorder()
			h.service.Handler().ServeHTTP(answer, request)
			return answer
		},
	}
}

func TestAC26ASignInIsRefusedForAMissingVerifierStateNonceOrRedirect(t *testing.T) {
	cases := refusals()
	maps.Copy(cases, refusalsAtExchange())
	for name, run := range cases {
		h := newHarness(t)
		answer := run(t, h)
		if answer.Code != http.StatusUnauthorized || sessionOf(answer) != nil && sessionOf(answer).Value != "" {
			t.Errorf("%s: got %d with a session", name, answer.Code)
		}
	}
}

func TestAC27ARefusedSignInLandsOnAPlainPageThatStartsAgainAndHoldsNoValue(t *testing.T) {
	h := newHarness(t)
	query, cookie := h.started(t, StartPath)
	h.idp.nonce = "another-nonce"
	answer := h.back(query.Get("state"), cookie)
	page := answer.Body.String()
	if answer.Code != http.StatusUnauthorized || !strings.Contains(page, `<a href="`+StartPath+`">Sign in again</a>`) ||
		answer.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("got %d %s", answer.Code, page)
	}
	recorded := fmt.Sprintf("%+v", h.events)
	for _, planted := range []string{code, "planted-refresh", secret, query.Get("state"), "eyJ"} {
		if strings.Contains(page, planted) || strings.Contains(recorded, planted) {
			t.Errorf("the page or a record holds %q", planted)
		}
	}
	if h.events[len(h.events)-1] != (Event{Kind: "refused", Issuer: shopName, Reason: "token"}) {
		t.Errorf("got %+v", h.events)
	}
}

func TestAC26ACrossSiteRequestIsToldApartFromTheConsolesOwn(t *testing.T) {
	h := newHarness(t)
	cases := map[string]struct {
		header map[string]string
		want   bool
	}{
		"same origin by fetch metadata": {map[string]string{"Sec-Fetch-Site": "same-origin"}, true},
		"same origin by origin":         {map[string]string{"Origin": public}, true},
		"another site": {
			map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://x.example"}, false,
		},
		"neither shown": {map[string]string{}, false},
	}
	for name, c := range cases {
		request := post(public+"/api/approvals/a-1", nil)
		for key, value := range c.header {
			request.Header.Set(key, value)
		}
		if got := h.service.SameSite(request); got != c.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
	if h.service.Redirect() != public+CallbackPath {
		t.Error("the redirect address is not the public address's")
	}
}
