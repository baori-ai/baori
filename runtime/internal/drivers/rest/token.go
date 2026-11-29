package rest

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/scheduler"
)

// DefaultEarly is how long before a token's expiry it is fetched again.
const DefaultEarly = 5 * time.Minute

const redacted = "[redacted]"

// ErrSignIn wraps a token that could not be had, with no value the sign-in sent or got.
var ErrSignIn = errors.New("signing in to the provider failed")

// Token is a bearer token and when it expires; a zero Expires never does. It prints and logs as redacted, so a token
// that reaches a format verb or a log line by mistake shows nothing.
type Token struct {
	Value   string
	Expires time.Time
}

// String hides the value.
func (Token) String() string { return redacted }

// GoString hides the value.
func (Token) GoString() string { return redacted }

// LogValue hides the value.
func (Token) LogValue() slog.Value { return slog.StringValue(redacted) }

// Tokens holds one token in memory and fetches it again shortly before it expires or once a call was refused 401.
type Tokens struct {
	// Fetch signs in and gives a fresh token; its error must hold no secret, and it is wrapped in ErrSignIn.
	Fetch func(ctx context.Context) (Token, error)
	// Clock reads the time; nil is the system clock.
	Clock scheduler.Clock
	// Early is how long before expiry a token is fetched again; zero is DefaultEarly.
	Early time.Duration
	mu    sync.Mutex
	held  Token
	ok    bool
}

// Static gives Tokens that always hand out one token that never expires, as a DigitalOcean access token is.
func Static(value string) *Tokens {
	return &Tokens{Fetch: func(context.Context) (Token, error) { return Token{Value: value}, nil }}
}

// Value gives the held token, fetching a fresh one when none is held or the held one is about to expire.
func (t *Tokens) Value(ctx context.Context) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.ok && t.fresh() {
		return t.held.Value, nil
	}
	if t.Fetch == nil {
		return "", fmt.Errorf("%w: no way to sign in is set", ErrSignIn)
	}
	token, err := t.Fetch(ctx)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrSignIn, err)
	}
	if token.Value == "" {
		return "", fmt.Errorf("%w: the sign-in gave an empty token", ErrSignIn)
	}
	t.held, t.ok = token, true
	return token.Value, nil
}

func (t *Tokens) fresh() bool {
	if t.held.Expires.IsZero() {
		return true
	}
	early := t.Early
	if early <= 0 {
		early = DefaultEarly
	}
	clock := t.Clock
	if clock == nil {
		clock = scheduler.SystemClock{}
	}
	return clock.Now().Add(early).Before(t.held.Expires)
}

// Drop forgets the held token, so the next call signs in again.
func (t *Tokens) Drop() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.held, t.ok = Token{}, false
}

// Exchange posts an OAuth 2.0 token request form to path on the client, as the Entra client credentials grant and the
// Google service-account JWT bearer grant are, and gives the access token with its expiry. A refusal names only the
// status and the OAuth error code, never the form or the answer.
func (c *Client) Exchange(ctx context.Context, path string, form url.Values) (Token, error) {
	header := http.Header{}
	header.Set("Content-Type", "application/x-www-form-urlencoded")
	request := Request{Method: http.MethodPost, Path: path, Header: header, Body: []byte(form.Encode())}
	var answer struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
		TokenType   string `json:"token_type"`
	}
	answered, err := c.Do(ctx, request)
	if err != nil {
		return Token{}, err
	}
	if answered.Decode(&answer) != nil {
		return Token{}, fmt.Errorf("the %s token answer cannot be read", c.Provider)
	}
	if answer.AccessToken == "" || (answer.TokenType != "" && !strings.EqualFold(answer.TokenType, "Bearer")) {
		return Token{}, fmt.Errorf("the %s token answer holds no bearer access token", c.Provider)
	}
	expires := time.Time{}
	if answer.ExpiresIn > 0 {
		expires = c.clock().Now().Add(time.Duration(answer.ExpiresIn) * time.Second)
	}
	return Token{Value: answer.AccessToken, Expires: expires}, nil
}
