// Package console is the console's own sign-in: OpenID Connect authorization code with PKCE only, hosted by the guard
// against the issuer config/signin.ts names for the console. It reuses the hosted sign-in's PKCE challenge and random
// values, checks the ID token with callers.Verifier, and keeps its pending flows and its sessions behind the
// store.ConsoleSessions seam, each found by a hashed digest and never by its value, so a session survives a guard
// restart. No code, verifier, token or session id is ever logged, recorded or part of an error.
package console

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers"
	"github.com/baori-ai/baori/runtime/internal/signin"
	"github.com/baori-ai/baori/runtime/internal/store"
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

// pendingFor is how long a started sign-in may take; the session bounds come from the console config.
const pendingFor = 10 * time.Minute

// The sizes of the random values, in bytes.
const (
	stateSize    = 24
	verifierSize = 48
	sessionSize  = 32
)

// Event is one console sign-in as the guard audits it: the kind, the issuer's name, a reason word, and for a finished
// sign-in who signed in and when. Never a code, state, nonce, token or session value.
type Event struct {
	Kind   string
	Issuer string
	Reason string
	Who    string
	At     time.Time
}

// Options wire the console sign-in: the console config, the verifier of its ID tokens, the durable console sessions,
// the guard's public address, the fenced network to the token endpoint, the clock, the random source and where its
// events go.
type Options struct {
	Console  callers.Console
	Verifier *callers.Verifier
	Sessions store.ConsoleSessions
	Public   string
	Network  http.RoundTripper
	Now      func() time.Time
	Random   io.Reader
	Record   func(Event)
	// Exchanger trades a code for the person when the console's issuer is not a generic one, as the Egret issuer
	// does. Nil exchanges at the token endpoint and checks the ID token.
	Exchanger Exchanger
	// Holder keeps a confirmation for a step-up challenge server side. Nil serves no step-up sign-in.
	Holder Holder
}

// Exchanger trades the code of a started sign-in for the verified person, the browser never seeing a token.
type Exchanger interface {
	Exchange(ctx context.Context, code string, started store.ConsolePending) (callers.Person, error)
}

// Holder keeps the confirmation of a step-up challenge server side, so the browser only ever carries its id.
type Holder interface {
	Hold(ctx context.Context, challengeID, confirmation string) error
}

// Service is the console sign-in over the store seam.
type Service struct {
	options Options
}

// New returns the console sign-in.
func New(options Options) *Service {
	return &Service{options: options}
}

// Window is how long this console's sign-in vouches for a high-risk answer.
func (s *Service) Window() time.Duration {
	return s.options.Console.Issuer.Window()
}

// PaneOrigin is Egret's product origin, the one origin the framed console pane allows to frame it.
func (s *Service) PaneOrigin() string {
	return s.options.Console.PaneOrigin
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

// recordFor audits a finished sign-in naming the person it was for and when; a started or refused one names neither,
// and its log line carries the time.
func (s *Service) recordFor(kind, reason, who string) {
	if s.options.Record != nil {
		s.options.Record(Event{
			Kind: kind, Issuer: s.options.Console.Issuer.Name, Reason: reason, Who: who, At: s.options.Now(),
		})
	}
}

// digest is the hash a single-use value is found by, so the value itself is never kept.
func digest(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

// start sends the browser to the issuer with a fresh state, nonce and S256 challenge, the state kept in a cookie
// bound to this browser and the pending kept by the digest of that state. With fresh=1 the issuer is asked to sign the
// person in again, for a re-confirmation, and a return path brings the person back to the card they came from,
// whichever way the sign-in ends.
func (s *Service) start(w http.ResponseWriter, r *http.Request) {
	state, errState := signin.RandomText(s.options.Random, stateSize)
	nonce, errNonce := s.nonceFor(r)
	verifier, errVerifier := signin.RandomText(s.options.Random, verifierSize)
	if errState != nil || errNonce != nil || errVerifier != nil {
		s.refuse(w, "random")
		return
	}
	pending := store.ConsolePending{
		Digest: digest(state), Nonce: nonce, Verifier: verifier, Redirect: s.Redirect(),
		Back: backTo(r.URL.Query().Get("return")), ExpiresAt: s.options.Now().Add(pendingFor),
	}
	if s.options.Sessions.SaveConsolePending(pending) != nil {
		s.refuse(w, "store")
		return
	}
	http.SetCookie(w, s.cookie(stateCookie, state, http.SameSiteLaxMode, pendingFor))
	query := url.Values{
		"response_type": {"code"}, "client_id": {s.options.Console.ClientID}, "redirect_uri": {s.Redirect()},
		"scope": {"openid"}, "state": {state}, "nonce": {nonce}, "code_challenge": {signin.Challenge(verifier)},
		"code_challenge_method": {"S256"},
	}
	challenge, stepUp := challengeOf(nonce)
	if stepUp && s.options.Console.Issuer.Egret() {
		query.Set("challenge", challenge)
	}
	if stepUp || r.URL.Query().Get("fresh") == "1" {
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

// cookie is always HttpOnly and Secure. A console that may be framed as Egret's pane keeps its cookies partitioned to
// that top-level site and sends them in the frame, so no other site's frame ever sees them.
func (s *Service) cookie(name, value string, same http.SameSite, life time.Duration) *http.Cookie {
	framed := s.options.Console.PaneOrigin != ""
	if framed {
		same = http.SameSiteNoneMode
	}
	return &http.Cookie{ //nolint:gosec // always HttpOnly and Secure, Lax only for the state
		Name: name, Value: value, Path: "/", HttpOnly: true, Secure: true, SameSite: same,
		MaxAge: int(life / time.Second), Partitioned: framed,
	}
}
