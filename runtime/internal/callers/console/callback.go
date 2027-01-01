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
	"github.com/baori-ai/baori/runtime/internal/proxied"
	"github.com/baori-ai/baori/runtime/internal/signin"
	"github.com/baori-ai/baori/runtime/internal/store"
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
	case started.Verifier == "":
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
func (s *Service) refuseTo(w http.ResponseWriter, r *http.Request, started store.ConsolePending, reason string) {
	if started.Back == "" {
		s.refuse(w, reason)
		return
	}
	s.record("refused", reason)
	http.Redirect(w, r, returning(started.Back, NotReconfirmed), http.StatusSeeOther)
}

func (s *Service) take(state string) (store.ConsolePending, bool) {
	started, err := s.options.Sessions.TakeConsolePending(digest(state), s.options.Now())
	return started, err == nil
}

// atRedirect says whether the callback came to the exact redirect address the sign-in was started with.
func (s *Service) atRedirect(r *http.Request, started store.ConsolePending) bool {
	want, err := url.Parse(started.Redirect)
	return err == nil && started.Redirect == s.Redirect() && strings.EqualFold(proxied.Host(r), want.Host) &&
		r.URL.Path == want.Path
}

func (s *Service) finish(w http.ResponseWriter, r *http.Request, started store.ConsolePending) {
	person, reason, sentence := s.person(r.Context(), r.URL.Query().Get("code"), started)
	if reason != "" && sentence != "" && started.Back == "" {
		s.refuseSaying(w, reason, sentence)
		return
	}
	if reason != "" {
		s.refuseTo(w, r, started, reason)
		return
	}
	if !s.firstUse(started.Nonce) {
		s.refuseTo(w, r, started, "replay")
		return
	}
	id, err := signin.RandomText(s.options.Random, sessionSize)
	if err != nil {
		s.refuseTo(w, r, started, "random")
		return
	}
	if !s.open(r, id, person) {
		s.refuseTo(w, r, started, "store")
		return
	}
	http.SetCookie(w, s.cookie(SessionCookie, id, http.SameSiteStrictMode, s.options.Console.Absolute))
	if challenge, stepUp := challengeOf(started.Nonce); stepUp {
		s.recordFor("stepped-up", "", person.Name())
		http.Redirect(w, r, returning(started.Back, Reconfirmed)+"&challenge="+url.QueryEscape(challenge),
			http.StatusSeeOther)
		return
	}
	s.recordFor("signed-in", "", person.Name())
	if started.Back != "" {
		http.Redirect(w, r, returning(started.Back, Reconfirmed), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// person trades the code for the verified person: through the issuer's own exchanger, or at the token endpoint with
// the ID token checked, a step-up sign-in held as the confirmation of its challenge. It gives a reason word on refusal,
// and the sentence the exchanger's refusal says to the person when it has one.
func (s *Service) person(
	ctx context.Context, code string, started store.ConsolePending,
) (person callers.Person, reason, sentence string) {
	if s.options.Exchanger != nil {
		exchanged, err := s.options.Exchanger.Exchange(ctx, code, started)
		if err != nil {
			return callers.Person{}, "exchange", sentenceOf(err)
		}
		return exchanged, "", ""
	}
	person, reason = s.verified(ctx, code, started)
	return person, reason, ""
}

// sentenceOf is what a refusal says the person does next, when it says so.
func sentenceOf(err error) string {
	var said interface{ Sentence() string }
	if errors.As(err, &said) {
		return said.Sentence()
	}
	return ""
}

// verified exchanges the code at the token endpoint and checks the ID token. It gives a reason word on refusal.
func (s *Service) verified(ctx context.Context, code string, started store.ConsolePending) (callers.Person, string) {
	token, err := s.exchange(ctx, code, started)
	if err != nil {
		return callers.Person{}, "exchange"
	}
	person, err := s.options.Verifier.VerifyID(token, s.options.Console, callers.IDCheck{
		Nonce: started.Nonce, Now: s.options.Now(), Reconfirm: started.Back != "",
	})
	if err != nil {
		return callers.Person{}, "token"
	}
	if challenge, stepUp := challengeOf(started.Nonce); stepUp &&
		(s.options.Holder == nil || s.options.Holder.Hold(ctx, challenge, started.Nonce+" "+token) != nil) {
		return callers.Person{}, "step-up"
	}
	return person, ""
}

// firstUse records an ID-token nonce's first use, retained for the whole absolute session, so a replayed statement is
// refused.
func (s *Service) firstUse(nonce string) bool {
	now := s.options.Now()
	first, err := s.options.Sessions.RecordConsoleNonce(digest(nonce), now, now.Add(s.options.Console.Absolute))
	return err == nil && first
}

// open drops the session the browser held and keeps a new one scoped to the console's environment and company, with a
// last-seen idle bound and an absolute bound.
func (s *Service) open(r *http.Request, id string, person callers.Person) bool {
	if old, missing := r.Cookie(SessionCookie); missing == nil {
		_ = s.options.Sessions.DropConsoleSession(digest(old.Value))
	}
	now := s.options.Now()
	return s.options.Sessions.SaveConsoleSession(store.ConsoleSession{
		Digest: digest(id), Issuer: person.Issuer, Subject: person.Subject,
		Environment: s.options.Console.Environment, Company: s.options.Console.Company, AuthTime: person.AuthTime,
		AMR:    person.AMR,
		IdleAt: now.Add(s.options.Console.Idle), AbsoluteAt: now.Add(s.options.Console.Absolute),
	}) == nil
}

// exchange trades the code for an ID token at the issuer's token endpoint, with the exact redirect address and the
// verifier, through the fenced network.
func (s *Service) exchange(ctx context.Context, code string, started store.ConsolePending) (string, error) {
	form := url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {started.Redirect},
		"client_id": {s.options.Console.ClientID}, "code_verifier": {started.Verifier},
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
<p>{{sentence}}</p>
<p><a href="{{start}}">Sign in again</a></p></main></body></html>
`

// refusedSentence is what the refused page says when the refusal names nothing more.
const refusedSentence = "The sign-in could not be completed, so you are not signed in. Nothing was changed."

// refuse answers a refused sign-in with the plain page and records why, by a reason word only.
func (s *Service) refuse(w http.ResponseWriter, reason string) {
	s.refuseSaying(w, reason, refusedSentence)
}

// refuseSaying answers a refused sign-in with the plain page saying the sentence, and records why by a reason word.
func (s *Service) refuseSaying(w http.ResponseWriter, reason, sentence string) {
	s.record("refused", reason)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusUnauthorized)
	page := strings.Replace(RefusedPage, "{{sentence}}", html.EscapeString(sentence), 1)
	_, _ = io.WriteString(w, strings.Replace(page, "{{start}}", html.EscapeString(StartPath), 1))
}

// Session gives the person a request's session cookie names, while the session lasts, moving its last-seen idle bound
// forward by the console's idle length but never past the absolute bound, so the idle bound always wins.
func (s *Service) Session(r *http.Request) (callers.Person, bool) {
	cookie, err := r.Cookie(SessionCookie)
	if err != nil {
		return callers.Person{}, false
	}
	now := s.options.Now()
	held, err := s.options.Sessions.RenewConsoleSession(digest(cookie.Value), now, now.Add(s.options.Console.Idle))
	if err != nil {
		return callers.Person{}, false
	}
	return callers.Person{
		Kind: callers.KindUser, Issuer: held.Issuer, Subject: held.Subject, AuthTime: held.AuthTime, AMR: held.AMR,
	}, true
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
