package server_test

import (
	"cmp"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/callers"
	"github.com/baori-ai/baori/runtime/internal/callers/console"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/signing"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

const (
	consoleHost   = "guard.shop.example"
	consoleOrigin = "https://" + consoleHost
	originHeader  = "Origin"
	contentType   = "Content-Type"
)

// shopIDP plays the issuer's token endpoint for the console sign-in: it signs an ID token with the nonce it is told.
type shopIDP struct {
	key      *ecdsa.PrivateKey
	nonce    string
	subject  string
	authTime time.Time
	token    string
	verifier string
	refresh  string
}

func (p *shopIDP) RoundTrip(request *http.Request) (*http.Response, error) {
	signedIn := p.authTime
	if signedIn.IsZero() {
		signedIn = time.Now()
	}
	if request.Body != nil {
		form, _ := io.ReadAll(request.Body)
		values, _ := url.ParseQuery(string(form))
		p.verifier = values.Get("code_verifier")
	}
	token, _ := signing.SignJWT(p.key, "k", map[string]any{
		"iss": shopIssuer, "aud": "console-client", subClaim: cmp.Or(p.subject, "00u-sara"), "nonce": p.nonce,
		"exp": time.Now().Add(time.Hour).Unix(), "auth_time": signedIn.Unix(), "amr": []string{"uv"},
		"environment": "prod", "company": "acme",
	})
	p.token = token
	body := fmt.Sprintf(`{"id_token":%q,"refresh_token":%q}`, token, cmp.Or(p.refresh, "refresh"))
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Request: request}, nil
}

type consoleSite struct {
	*site
	idp    *shopIDP
	people string
}

func newConsoleSite(t *testing.T, more ...func(*server.Options)) *consoleSite {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	people := filepath.Join(t.TempDir(), "approvers.json")
	file := `{"format":1,"people":{"sara":{"roles":["support-lead","finance"],"channels":{},` +
		`"users":{"shop":"00u-sara"}},"sam":{"roles":["support-lead"],"channels":{},"users":{"partner":"00u-sara"}}}}`
	if err := os.WriteFile(people, []byte(file), 0o600); err != nil {
		t.Fatal(err)
	}
	idp := &shopIDP{key: key}
	issuer := callers.Issuer{Name: shopName, URL: shopIssuer, Person: subClaim, Kinds: []string{"user"}}
	verifier := &callers.Verifier{Issuers: []callers.Issuer{issuer}, Keys: func(string) signing.KeyLookup {
		return func(string) (signing.JWK, error) { return signing.JWK{Public: key.Public()}, nil }
	}}
	s := newSiteWith(t, func(options *server.Options) {
		options.AllowRemote, options.Approvers = true, approvers.File{Path: people}
		options.Console = console.New(console.Options{
			Console: callers.Console{
				Issuer: issuer, ClientID: "console-client", Authorize: shopIssuer + "/a", Token: shopIssuer + "/t",
				Environment: "prod", Company: "acme", Idle: time.Hour, Absolute: 8 * time.Hour,
			},
			Verifier: verifier, Sessions: memory.NewConsole(), Public: consoleOrigin, Network: idp, Now: time.Now,
			Random: rand.Reader,
		})
		for _, change := range more {
			change(options)
		}
	})
	return &consoleSite{site: s, idp: idp, people: people}
}

func (s *consoleSite) send(method, path string, header http.Header, cookies ...*http.Cookie) *http.Response {
	s.t.Helper()
	request, err := http.NewRequestWithContext(context.Background(), method, s.url+path, strings.NewReader(""))
	if err != nil {
		s.t.Fatal(err)
	}
	request.Host = consoleHost
	for name, values := range header {
		request.Header[name] = values
	}
	for _, cookie := range cookies {
		request.AddCookie(cookie)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(request)
	if err != nil {
		s.t.Fatal(err)
	}
	return response
}

func (s *consoleSite) signIn() *http.Cookie {
	s.t.Helper()
	started := s.send(http.MethodGet, console.StartPath, nil)
	closeBody(started)
	location, _ := url.Parse(started.Header.Get("Location"))
	s.idp.nonce = location.Query().Get("nonce")
	back := s.send(http.MethodGet, console.CallbackPath+"?code=c&state="+location.Query().Get("state"), nil,
		started.Cookies()...)
	closeBody(back)
	for _, cookie := range back.Cookies() {
		if cookie.Name == console.SessionCookie && cookie.Value != "" {
			return cookie
		}
	}
	s.t.Fatalf("no session after signing in: %d", back.StatusCode)
	return nil
}

func (s *consoleSite) answer(session *http.Cookie, header http.Header, revision int) (int, string) {
	s.t.Helper()
	body := fmt.Sprintf(`{"decision":"approved","revision":%d}`, revision)
	request, err := http.NewRequestWithContext(context.Background(), http.MethodPost,
		s.url+"/api/approvals/"+s.pendingID(), strings.NewReader(body))
	if err != nil {
		s.t.Fatal(err)
	}
	request.Host, request.Header = consoleHost, header
	request.Header.Set(contentType, jsonType)
	request.AddCookie(session)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		s.t.Fatal(err)
	}
	defer closeBody(response)
	data, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(data)
}

func TestAC26ASignedInApproverAnswersAsTheMappedPersonAndACrossSiteAnswerIsRefused(t *testing.T) {
	s := newConsoleSite(t)
	s.startRefund()
	s.engine.Wait()
	revision := s.listedRevision()
	session := s.signIn()
	crossSite := http.Header{originHeader: {"https://evil.example"}, "Sec-Fetch-Site": {"cross-site"}}
	if status, body := s.answer(session, crossSite, revision); status != http.StatusForbidden {
		t.Fatalf("a cross-site answer: got %d %s", status, body)
	}
	if status, body := s.answer(session, http.Header{}, revision); status != http.StatusForbidden ||
		!strings.Contains(body, "another site") {
		t.Fatalf("an answer showing no origin: got %d %s", status, body)
	}
	early := s.send(http.MethodGet, "/api/approvals", nil, session)
	closeBody(early)
	if early.StatusCode != http.StatusOK {
		t.Fatalf("a mapped approver could not list a pending approval: %d", early.StatusCode)
	}
	status, body := s.answer(session, http.Header{originHeader: {consoleOrigin}}, revision)
	if status != http.StatusOK || !strings.Contains(body, `"by":"sara"`) {
		t.Fatalf("a signed-in answer: got %d %s", status, body)
	}
	listed := s.send(http.MethodGet, "/api/approvals", nil, session)
	closeBody(listed)
	if listed.StatusCode != http.StatusOK {
		t.Errorf("a mapped approver could not list approvals: %d", listed.StatusCode)
	}
}

func TestAC27ARefusedSignInLandsOnAPlainPageThatStartsSignInAgain(t *testing.T) {
	s := newConsoleSite(t)
	refused := s.send(http.MethodGet, console.CallbackPath+"?code=planted-code&state=forged", nil)
	defer closeBody(refused)
	page, _ := io.ReadAll(refused.Body)
	if refused.StatusCode != http.StatusUnauthorized || strings.Contains(string(page), "planted-code") ||
		!strings.Contains(string(page), `<a href="`+console.StartPath+`">Sign in again</a>`) {
		t.Fatalf("got %d %s", refused.StatusCode, page)
	}
	again := s.send(http.MethodGet, console.StartPath, nil)
	closeBody(again)
	if again.StatusCode != http.StatusFound || !strings.HasPrefix(again.Header.Get("Location"), shopIssuer+"/a?") {
		t.Errorf("the link did not start a sign-in: %d %s", again.StatusCode, again.Header.Get("Location"))
	}
}

func TestAC26AConsoleSessionMustMapToAnApproverAndAnswerPlainly(t *testing.T) {
	s := newConsoleSite(t)
	s.startRefund()
	s.engine.Wait()
	revision := s.listedRevision()
	same := http.Header{originHeader: {consoleOrigin}}
	session := s.signIn()
	request, _ := http.NewRequestWithContext(context.Background(), http.MethodPost,
		s.url+"/api/approvals/"+s.pendingID(), strings.NewReader(`{"decision":"maybe","revision":1}`))
	request.Host, request.Header = consoleHost, http.Header{originHeader: {consoleOrigin}, contentType: {jsonType}}
	request.AddCookie(session)
	response, err := http.DefaultClient.Do(request)
	if err != nil || response.StatusCode != http.StatusBadRequest {
		t.Fatalf("an unknown decision: %v %v", response, err)
	}
	closeBody(response)
	s.idp.subject = strangerSub
	if status, body := s.answer(s.signIn(), same, revision); status != http.StatusForbidden ||
		!strings.Contains(body, "approvers.json names no approver") {
		t.Errorf("an unmapped person: got %d %s", status, body)
	}
	unknown, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, s.url+"/api/approvals/none",
		strings.NewReader(`{"decision":"approved","revision":1}`))
	unknown.Host, unknown.Header = consoleHost, http.Header{originHeader: {consoleOrigin}, contentType: {jsonType}}
	s.idp.subject = ""
	unknown.AddCookie(s.signIn())
	if answered, err := http.DefaultClient.Do(unknown); err != nil || answered.StatusCode != http.StatusNotFound {
		t.Errorf("an unknown approval: %v %v", answered, err)
	} else {
		closeBody(answered)
	}
	forged := &http.Cookie{
		Name: console.SessionCookie, Value: "forged", HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode,
	}
	listed := s.send(http.MethodGet, "/api/approvals", nil, forged)
	closeBody(listed)
	keyed := s.send(http.MethodGet, "/api/approvals", http.Header{"Authorization": {"Bearer not-a-key"}}, session)
	closeBody(keyed)
	if listed.StatusCode != http.StatusUnauthorized || keyed.StatusCode != http.StatusUnauthorized {
		t.Errorf("a forged session or a wrong key beside one: got %d and %d", listed.StatusCode, keyed.StatusCode)
	}
}

func TestAC28AKeyIsNeverTakenForASignedInApprover(t *testing.T) {
	s, _, _ := routedSite(t)
	if got := s.fetch(http.MethodGet, "/api/approvals", s.keys.other, ""); got.status != http.StatusOK ||
		strings.Contains(got.body, `"runId"`) {
		t.Errorf("a key that may not run refund: got %d %s", got.status, got.body)
	}
}
