package vendortest

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// OAuthScript is how the fixture OAuth server behaves. Change it with Set.
type OAuthScript struct {
	// Granted is the scopes the vendor grants, every scope asked when nil.
	Granted []string
	// ExpiresIn is the lifetime the token answer gives in seconds; zero leaves expires_in out.
	ExpiresIn int
	// RejectRefresh answers a refresh with invalid_grant, echoing the refresh token in the error body.
	RejectRefresh bool
	// RejectCode answers a code exchange with invalid_grant, echoing the code in the error body.
	RejectCode bool
	// Down answers the token and revoke addresses with a 503.
	Down bool
	// Delay holds every token answer this long, so a caller's timeout runs out first.
	Delay time.Duration
	// Hold, when set, holds each refresh answer until it is closed, so two callers meet at it.
	Hold chan struct{}
	// Rotate gives a new refresh token with each refresh and forgets the one it replaced.
	Rotate bool
	// Unauthorized answers the next calls of the API 401, whatever the token.
	Unauthorized int
	// RequireScope refuses a token request that carries no scope field, as Zendesk's token address does.
	RequireScope bool
	// InvalidScope answers every token request 400 invalid_scope.
	InvalidScope bool
	// CommaScope writes the granted scopes comma-separated, as GitHub's token answer does.
	CommaScope bool
}

// OAuth is a fixture vendor with an authorize, token and revoke address and an API that answers only a token it gave.
// It counts exchanges and refreshes, and records which account each API call's token belongs to.
type OAuth struct {
	roots    *x509.CertPool
	listener *pipes
	server   *http.Server
	// Secret is the client secret the token address accepts.
	Secret string
	// Canary starts every token the fixture mints, so a test can sweep for it.
	Canary string

	mu        sync.Mutex
	script    OAuthScript
	codes     map[string]grant
	used      map[string]bool
	access    map[string]string
	refresh   map[string]string
	minted    int
	exchanges int
	refreshes int
	revoked   []string
	calls     []string
	scopes    []string
	reached   []string
}

type grant struct {
	account   string
	challenge string
	method    string
	scopes    []string
}

// NewOAuth starts a fixture OAuth server whose certificate is valid for each host named.
func NewOAuth(hosts ...string) *OAuth {
	certificate, roots := certify(hosts)
	o := &OAuth{
		roots: roots, listener: newPipes(), Secret: "fixture-client-secret", Canary: "canary",
		codes: map[string]grant{}, used: map[string]bool{}, access: map[string]string{}, refresh: map[string]string{},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /authorize", o.authorize)
	mux.HandleFunc("GET /oauth/authorize", o.authorize)
	mux.HandleFunc("POST /token", o.token)
	mux.HandleFunc("POST /{tenant}/oauth2/v2.0/token", o.token)
	mux.HandleFunc("POST /revoke", o.revoke)
	mux.HandleFunc("POST /oauth/{family}/token", o.token)
	mux.HandleFunc("POST /oauth/{family}/token/revoke", o.revoke)
	mux.HandleFunc("DELETE /api/v2/oauth/tokens/current", o.revokeCurrent)
	mux.HandleFunc("GET /login/oauth/authorize", o.authorize)
	mux.HandleFunc("POST /login/oauth/access_token", o.token)
	mux.HandleFunc("DELETE /applications/{client}/grant", o.revokeGrant)
	mux.HandleFunc("/", o.api)
	o.server = &http.Server{
		Handler: mux, ReadHeaderTimeout: time.Minute,
		TLSConfig: &tls.Config{Certificates: []tls.Certificate{certificate}, NextProtos: []string{"http/1.1"}},
	}
	go func() { _ = o.server.ServeTLS(o.listener, "", "") }()
	return o
}

// Close stops the server.
func (o *OAuth) Close() { _ = o.server.Close() }

// Roots is the pool that trusts the fixture's certificate.
func (o *OAuth) Roots() *x509.CertPool { return o.roots }

// Dial connects to the fixture whatever the address.
func (o *OAuth) Dial(context.Context, string, string) (net.Conn, error) { return o.listener.dial() }

// Transport reaches the fixture for any host, trusting its certificate.
func (o *OAuth) Transport() *http.Transport {
	return &http.Transport{
		DialContext: o.Dial, TLSClientConfig: &tls.Config{RootCAs: o.roots, MinVersion: tls.VersionTLS12},
	}
}

// Set changes the script under the fixture's lock.
func (o *OAuth) Set(change func(*OAuthScript)) {
	o.mu.Lock()
	defer o.mu.Unlock()
	change(&o.script)
}

// Counts gives how many code exchanges and refreshes reached the token address.
func (o *OAuth) Counts() (exchanges, refreshes int) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.exchanges, o.refreshes
}

// Revoked lists the tokens the revoke address received.
func (o *OAuth) Revoked() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]string(nil), o.revoked...)
}

// Reached lists the method, path and content type of each token and revoke request, in order.
func (o *OAuth) Reached() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]string(nil), o.reached...)
}

// Calls lists the account of each API call's token in order, "unknown" for a token the fixture never gave.
func (o *OAuth) Calls() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]string(nil), o.calls...)
}

// authorize stands in for the person approving at the vendor: it keeps the challenge and redirects back with a code,
// naming the account the test asks for in its account parameter, or with error=access_denied when deny is set.
func (o *OAuth) authorize(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	back, err := url.Parse(query.Get("redirect_uri"))
	if err != nil || back.Scheme == "" {
		http.Error(w, "bad redirect", http.StatusBadRequest)
		return
	}
	answer := url.Values{"state": {query.Get("state")}}
	if query.Get("deny") != "" {
		answer.Set("error", "access_denied")
	} else {
		o.mu.Lock()
		o.minted++
		code := fmt.Sprintf("%s-code-%d", o.Canary, o.minted)
		o.codes[code] = grant{
			account: query.Get("account"), challenge: query.Get("code_challenge"),
			method: query.Get("code_challenge_method"), scopes: strings.Fields(query.Get("scope")),
		}
		o.mu.Unlock()
		answer.Set("code", code)
	}
	back.RawQuery = answer.Encode()
	http.Redirect(w, r, back.String(), http.StatusFound) //nolint:gosec // a fixture sends back where the test says
}
