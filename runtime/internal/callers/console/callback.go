package console

import (
	"context"
	"encoding/json"
	"errors"
	"html"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers"
	"github.com/baori-ai/baori/runtime/internal/signin"
)

// The bounds of the token exchange: how long it may take and how much of its answer is read.
const (
	exchangeFor   = 10 * time.Second
	exchangeLimit = 1 << 16
)

// errExchange marks a token exchange the issuer refused or that could not be read. It never holds a value.
var errExchange = errors.New("the issuer did not give an ID token")

// callback finishes a sign-in: the state must match the browser's cookie and a started sign-in, the callback must
// arrive at the exact redirect address, the code is exchanged with the PKCE verifier, and the ID token must verify
// with the nonce. A new session replaces any the browser held.
func (s *Service) callback(w http.ResponseWriter, r *http.Request) {
	state := r.URL.Query().Get("state")
	cookie, err := r.Cookie(stateCookie)
	http.SetCookie(w, s.cookie(stateCookie, "", http.SameSiteLaxMode, -time.Second))
	if err != nil || state == "" || cookie.Value != state {
		s.refuse(w, "state")
		return
	}
	started, found := s.take(state)
	switch {
	case !found:
		s.refuse(w, "state")
	case started.verifier == "":
		s.refuseTo(w, r, started, "verifier")
	case !s.atRedirect(r, started):
		s.refuseTo(w, r, started, "redirect")
	case r.URL.Query().Get("code") == "":
		s.refuseTo(w, r, started, "no-code")
	default:
		s.finish(w, r, started)
	}
}

// refuseTo refuses a started sign-in: back on the card it came from when it named one, so the person sees the
// answer was not sent and the approval is still open, else on the plain page.
func (s *Service) refuseTo(w http.ResponseWriter, r *http.Request, started pending, reason string) {
	if started.back == "" {
		s.refuse(w, reason)
		return
	}
	s.record("refused", reason)
	http.Redirect(w, r, returning(started.back, NotReconfirmed), http.StatusSeeOther)
}

func (s *Service) take(state string) (pending, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	started, found := s.pending[state]
	delete(s.pending, state)
	return started, found && s.options.Now().Before(started.expires)
}

// atRedirect says whether the callback came to the exact redirect address the sign-in was started with.
func (s *Service) atRedirect(r *http.Request, started pending) bool {
	want, err := url.Parse(started.redirect)
	return err == nil && started.redirect == s.Redirect() && strings.EqualFold(r.Host, want.Host) &&
		r.URL.Path == want.Path
}

func (s *Service) finish(w http.ResponseWriter, r *http.Request, started pending) {
	token, err := s.exchange(r.Context(), r.URL.Query().Get("code"), started)
	if err != nil {
		s.refuseTo(w, r, started, "exchange")
		return
	}
	person, err := s.options.Verifier.VerifyID(token, s.options.Console, callers.IDCheck{
		Nonce: started.nonce, Now: s.options.Now(),
	})
	if err != nil {
		s.refuseTo(w, r, started, "token")
		return
	}
	id, err := signin.RandomText(s.options.Random, sessionSize)
	if err != nil {
		s.refuseTo(w, r, started, "random")
		return
	}
	s.mu.Lock()
	if old, missing := r.Cookie(SessionCookie); missing == nil {
		delete(s.sessions, old.Value)
	}
	s.sessions[id] = session{person: person, expires: s.options.Now().Add(sessionFor)}
	s.mu.Unlock()
	http.SetCookie(w, s.cookie(SessionCookie, id, http.SameSiteStrictMode, sessionFor))
	s.record("signed-in", "")
	if started.back != "" {
		http.Redirect(w, r, returning(started.back, Reconfirmed), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// exchange trades the code for an ID token at the issuer's token endpoint, with the exact redirect address and the
// verifier, through the fenced network.
func (s *Service) exchange(ctx context.Context, code string, started pending) (string, error) {
	form := url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {started.redirect},
		"client_id": {s.options.Console.ClientID}, "code_verifier": {started.verifier},
	}
	if s.options.Console.ClientSecret != "" {
		form.Set("client_secret", s.options.Console.ClientSecret)
	}
	ctx, cancel := context.WithTimeout(ctx, exchangeFor)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, s.options.Console.Token,
		strings.NewReader(form.Encode()))
	if err != nil {
		return "", errExchange
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := (&http.Client{Transport: s.options.Network, Timeout: exchangeFor}).Do(request)
	if err != nil {
		return "", errExchange
	}
	defer func() { _ = response.Body.Close() }()
	var answer struct {
		IDToken string `json:"id_token"`
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, exchangeLimit))
	if err != nil || response.StatusCode != http.StatusOK || json.Unmarshal(data, &answer) != nil ||
		answer.IDToken == "" {
		return "", errExchange
	}
	return answer.IDToken, nil
}

// RefusedPage is the plain page a refused sign-in lands on: what happened, and a link to start again.
const RefusedPage = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>Sign-in refused</title></head>
<body><main><h1>Sign-in refused</h1>
<p>The sign-in could not be completed, so you are not signed in. Nothing was changed.</p>
<p><a href="{{start}}">Sign in again</a></p></main></body></html>
`

// refuse answers a refused sign-in with the plain page and records why, by a reason word only.
func (s *Service) refuse(w http.ResponseWriter, reason string) {
	s.record("refused", reason)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusUnauthorized)
	_, _ = io.WriteString(w, strings.Replace(RefusedPage, "{{start}}", html.EscapeString(StartPath), 1))
}

// Session gives the person a request's session cookie names, while the session lasts.
func (s *Service) Session(r *http.Request) (callers.Person, bool) {
	cookie, err := r.Cookie(SessionCookie)
	if err != nil {
		return callers.Person{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	held, found := s.sessions[cookie.Value]
	if !found || !s.options.Now().Before(held.expires) {
		return callers.Person{}, false
	}
	return held.person, true
}

// SameSite says whether a request comes from the console's own pages: the browser says same-origin, or the Origin it
// sends is the guard's public origin. A request that shows neither is taken as cross-site.
func (s *Service) SameSite(r *http.Request) bool {
	if r.Header.Get("Sec-Fetch-Site") == "same-origin" {
		return true
	}
	public, err := url.Parse(s.options.Public)
	origin := r.Header.Get("Origin")
	return err == nil && origin != "" && strings.EqualFold(origin, public.Scheme+"://"+public.Host)
}
