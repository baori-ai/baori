package connector

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
)

// ErrSignIn marks a connection whose sign-in the far side refused or that expired: the source stops, named.
var ErrSignIn = errors.New("the sign-in was refused or has expired")

// renewBefore is how long before its expiry a short-lived token is renewed.
const renewBefore = time.Minute

// The settings a sign-in reads, as the build names them.
const (
	settingKey          = "key"
	settingClientID     = "clientId"
	settingClientSecret = "clientSecret"
	settingRefresh      = "refreshToken"
	settingTenant       = "tenant"
)

// Doer sends one request. The guard's own client reaches only a connection's hosts; a test records what is sent.
type Doer interface {
	Do(request *http.Request) (*http.Response, error)
}

// SignIn gives the credential header of one connection's live calls: its key as it is, or a short-lived token the
// guard asks for itself and keeps until a minute before it expires. Every value it holds or mints is a secret.
type SignIn struct {
	connection string
	declared   connections.SignIn
	settings   map[string]string
	doer       Doer
	now        func() time.Time
	secrets    Secrets

	mu      sync.Mutex
	token   string
	expires time.Time
}

// NewSignIn reads the settings a connection's sign-in needs from the guard's environment, by key name, and names the
// first one not set.
func NewSignIn(source Source, name string, doer Doer, now func() time.Time) (*SignIn, error) {
	connection := source.Table.Connections[name]
	declared := connections.SignIn{Kind: connections.SignInKey}
	if connection.SignIn != nil {
		declared = *connection.SignIn
	}
	settings, secrets := map[string]string{}, Secrets{}
	for _, read := range connection.Env {
		value := source.Env(read.Key)
		if value == "" {
			return nil, fmt.Errorf("%w: connection %s needs %s. Set it in .env or the environment",
				ErrNoKey, name, read.Key)
		}
		settings[read.Setting], secrets[read.Key] = value, value
	}
	for setting, value := range connection.Settings {
		if text, ok := value.(string); ok && settings[setting] == "" {
			settings[setting] = text
		}
	}
	if now == nil {
		now = time.Now
	}
	return &SignIn{
		connection: name, declared: declared, settings: settings, doer: doer, now: now,
		secrets: secrets,
	}, nil
}

// Secrets is every value the sign-in read or minted, so no sentence, event or log holds one.
func (s *SignIn) Secrets() Secrets {
	s.mu.Lock()
	defer s.mu.Unlock()
	held := Secrets{}
	for key, value := range s.secrets {
		held[key] = value
	}
	if s.token != "" {
		held[s.connection+" access token"] = s.token
	}
	return held
}

// Header gives the header name and value that sign one call in.
func (s *SignIn) Header(ctx context.Context) (string, string, error) {
	if s.declared.Kind == connections.SignInKey {
		header, prefix := s.declared.Header, s.declared.Prefix
		if header == "" {
			header, prefix = "Authorization", "Bearer"
		}
		value := s.settings[settingKey]
		if prefix != "" {
			value = prefix + " " + value
		}
		return header, value, nil
	}
	token, err := s.fresh(ctx)
	if err != nil {
		return "", "", err
	}
	return "Authorization", "Bearer " + token, nil
}

func (s *SignIn) fresh(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.token != "" && s.now().Before(s.expires.Add(-renewBefore)) {
		return s.token, nil
	}
	form := url.Values{"client_id": {s.settings[settingClientID]}, "client_secret": {s.settings[settingClientSecret]}}
	address := s.declared.Token
	switch s.declared.Kind {
	case connections.SignInPerson:
		form.Set("grant_type", "refresh_token")
		form.Set("refresh_token", s.settings[settingRefresh])
	case connections.SignInClientCredentials:
		form.Set("grant_type", "client_credentials")
		form.Set("scope", s.declared.Scope)
		address = strings.ReplaceAll(address, "{tenant}", url.PathEscape(s.settings[settingTenant]))
	default:
		return "", fmt.Errorf("%w: connection %s signs in by %s, which this guard does not know. Run baori build "+
			"again", ErrSignIn, s.connection, s.declared.Kind)
	}
	token, lifetime, err := s.ask(ctx, address, form)
	if err != nil {
		return "", err
	}
	s.token, s.expires = token, s.now().Add(lifetime)
	return token, nil
}

type minted struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int    `json:"expires_in"`
}

func (s *SignIn) ask(ctx context.Context, address string, form url.Values) (string, time.Duration, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, address, strings.NewReader(form.Encode()))
	if err != nil {
		return "", 0, fmt.Errorf("%w: connection %s has a token address that cannot be used", ErrSignIn, s.connection)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := s.doer.Do(request)
	if err != nil {
		return "", 0, fmt.Errorf("connection %s: the token address did not answer: %s", s.connection,
			s.secrets.Text(err.Error()))
	}
	defer func() { _ = response.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(response.Body, 1<<16))
	var answer minted
	if response.StatusCode != http.StatusOK || json.Unmarshal(body, &answer) != nil || answer.AccessToken == "" {
		return "", 0, fmt.Errorf("%w: connection %s in .baori/connections.json was refused a token (%d). Sign in "+
			"again or check its credentials", ErrSignIn, s.connection, response.StatusCode)
	}
	lifetime := time.Duration(answer.ExpiresIn) * time.Second
	if lifetime <= renewBefore {
		lifetime = renewBefore + time.Second
	}
	return answer.AccessToken, lifetime, nil
}
