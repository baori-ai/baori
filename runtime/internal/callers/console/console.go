// Package console is the console's own sign-in: OpenID Connect authorization code with PKCE only, hosted by the guard
// against the issuer config/signin.ts names for the console. It reuses the hosted sign-in's PKCE challenge and random
// values, checks the ID token with callers.Verifier, and keeps a session behind an HttpOnly, Secure, SameSite cookie,
// renewed at each sign-in. No code, verifier, token or session id is ever logged, recorded or part of an error.
package console

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers"
	"github.com/baori-ai/baori/runtime/internal/signin"
)

// The paths of the console sign-in.
const (
	Prefix       = "/console/sign-in/"
	StartPath    = Prefix + "start"
	CallbackPath = Prefix + "callback"
)

// The cookies: the session, and the state of a sign-in on its way.
const (
	SessionCookie = "baori_session"
	stateCookie   = "baori_sign_in"
)

// The bounds: how long a started sign-in may take, and how long a session lasts.
const (
	pendingFor = 10 * time.Minute
	sessionFor = 8 * time.Hour
)

// The sizes of the random values, in bytes.
const (
	stateSize    = 24
	verifierSize = 48
	sessionSize  = 32
)

// Event is one console sign-in as the guard logs it: the kind, the issuer's name and a reason. Never a value.
type Event struct {
	Kind   string
	Issuer string
	Reason string
}

// Options wire the console sign-in: the console config, the verifier of its ID tokens, the guard's public address,
// the fenced network to the token endpoint, the clock, the random source and where its events go.
type Options struct {
	Console  callers.Console
	Verifier *callers.Verifier
	Public   string
	Network  http.RoundTripper
	Now      func() time.Time
	Random   io.Reader
	Record   func(Event)
}

type pending struct {
	nonce    string
	verifier string
	redirect string
	back     string
	expires  time.Time
}

type session struct {
	person  callers.Person
	expires time.Time
}

// Service is the console sign-in with its started sign-ins and its sessions, held in this process.
type Service struct {
	options  Options
	mu       sync.Mutex
	pending  map[string]pending
	sessions map[string]session
}

// New returns the console sign-in.
func New(options Options) *Service {
	return &Service{options: options, pending: map[string]pending{}, sessions: map[string]session{}}
}

// Window is how long this console's sign-in vouches for a high-risk answer.
func (s *Service) Window() time.Duration {
	return s.options.Console.Issuer.Window()
}

// Redirect is the exact address to register with the issuer, from the public address only.
func (s *Service) Redirect() string {
	return strings.TrimRight(s.options.Public, "/") + CallbackPath
}

// Handler serves the start and the callback of the console sign-in.
func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+StartPath, s.start)
	mux.HandleFunc("GET "+CallbackPath, s.callback)
	return mux
}

func (s *Service) record(kind, reason string) {
	if s.options.Record != nil {
		s.options.Record(Event{Kind: kind, Issuer: s.options.Console.Issuer.Name, Reason: reason})
	}
}

// start sends the browser to the issuer with a fresh state, nonce and S256 challenge, the state kept in a cookie
// bound to this browser. With fresh=1 the issuer is asked to sign the person in again, for a re-confirmation, and a
// return path brings the person back to the card they came from, whichever way the sign-in ends.
func (s *Service) start(w http.ResponseWriter, r *http.Request) {
	state, errState := signin.RandomText(s.options.Random, stateSize)
	nonce, errNonce := signin.RandomText(s.options.Random, stateSize)
	verifier, errVerifier := signin.RandomText(s.options.Random, verifierSize)
	if errState != nil || errNonce != nil || errVerifier != nil {
		s.refuse(w, "random")
		return
	}
	s.mu.Lock()
	s.prune()
	s.pending[state] = pending{
		nonce: nonce, verifier: verifier, redirect: s.Redirect(), back: backTo(r.URL.Query().Get("return")),
		expires: s.options.Now().Add(pendingFor),
	}
	s.mu.Unlock()
	http.SetCookie(w, s.cookie(stateCookie, state, http.SameSiteLaxMode, pendingFor))
	query := url.Values{
		"response_type": {"code"}, "client_id": {s.options.Console.ClientID}, "redirect_uri": {s.Redirect()},
		"scope": {"openid"}, "state": {state}, "nonce": {nonce}, "code_challenge": {signin.Challenge(verifier)},
		"code_challenge_method": {"S256"},
	}
	if r.URL.Query().Get("fresh") == "1" {
		query.Set("prompt", "login")
		query.Set("max_age", "0")
	}
	joiner := "?"
	if strings.Contains(s.options.Console.Authorize, "?") {
		joiner = "&"
	}
	s.record("started", "")
	http.Redirect(w, r, s.options.Console.Authorize+joiner+query.Encode(), http.StatusFound)
}

// backTo is a return path the console may send a person back to: a path on this guard only, never another site.
func backTo(path string) string {
	parsed, err := url.Parse(path)
	if err != nil || !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || strings.Contains(path, "\\") ||
		parsed.Host != "" || parsed.Scheme != "" {
		return ""
	}
	return path
}

// Reconfirmed is the word a return path is given when a sign-in for a re-confirmation ends.
const (
	Reconfirmed     = "done"
	NotReconfirmed  = "failed"
	ReconfirmedWord = "reconfirm"
)

// returning sends the person back to the path they came from, with how the sign-in ended.
func returning(path, outcome string) string {
	joiner := "?"
	if strings.Contains(path, "?") {
		joiner = "&"
	}
	return path + joiner + ReconfirmedWord + "=" + outcome
}

func (s *Service) cookie(name, value string, same http.SameSite, life time.Duration) *http.Cookie {
	return &http.Cookie{ //nolint:gosec // always HttpOnly and Secure, Lax only for the state
		Name: name, Value: value, Path: "/", HttpOnly: true, Secure: true, SameSite: same,
		MaxAge: int(life / time.Second),
	}
}

func (s *Service) prune() {
	now := s.options.Now()
	for key, one := range s.pending {
		if !now.Before(one.expires) {
			delete(s.pending, key)
		}
	}
	for key, one := range s.sessions {
		if !now.Before(one.expires) {
			delete(s.sessions, key)
		}
	}
}
