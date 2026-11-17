package connector

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
)

// ErrSignIn marks a connection whose sign-in the far side refused or that expired: the source stops, named.
var ErrSignIn = errors.New("the sign-in was refused or has expired")

// headerAuthorization is the header a key or token is sent in when the package names no other.
const headerAuthorization = "Authorization"

// renewBefore is how long before its expiry a short-lived token is renewed.
const renewBefore = time.Minute

// pathKey is what a key sent in the address may hold.
var pathKey = regexp.MustCompile(`^[A-Za-z0-9:_-]+$`)

// The settings a sign-in reads, as the build names them.
const (
	settingKey          = "key"
	settingSecret       = "secret"
	settingClientID     = "clientId"
	settingClientSecret = "clientSecret"
	settingTenant       = "tenant"
)

// Tokens is the guard's custody of person sign-ins: the token of a connection for a tenant and actor, renewed when
// due, and every token it holds for a caller that scrubs them.
type Tokens interface {
	Token(ctx context.Context, connection, tenant, actor string) (string, error)
	Renew(ctx context.Context, connection, tenant, actor, used string) (string, error)
	Refuse(connection, tenant, actor string) error
	Secrets(connection, tenant, actor string) []string
}

// Doer sends one request. The guard's own client reaches only a connection's hosts; a test records what is sent.
type Doer interface {
	Do(request *http.Request) (*http.Response, error)
}

// SignIn gives the credential header of one connection's live calls: its key as it is, or a short-lived token the
// guard asks for itself and keeps until a minute before it expires. Every value it holds or mints is a secret.
type SignIn struct {
	connection string
	declared   connections.SignIn
	tokens     Tokens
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
	placedSecrets(name, declared, settings, secrets)
	if now == nil {
		now = time.Now
	}
	return &SignIn{
		connection: name, declared: declared, settings: settings, doer: doer, now: now,
		secrets: secrets, tokens: source.Tokens,
	}, nil
}

// placedSecrets adds the forms a key takes where it is placed: the basic auth pair, or the key escaped in an address.
func placedSecrets(name string, declared connections.SignIn, settings map[string]string, secrets Secrets) {
	if declared.Kind == connections.SignInKey && declared.Basic {
		secrets[name+" basic auth"] = basicAuth(settings)
	}
	if declared.Kind == connections.SignInKey && declared.Path {
		secrets[name+" key in the address"] = strings.ReplaceAll(settings[settingKey], ":", "%3A")
	}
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

// Sign puts a call's credential where the connection declares it: the key or a minted token in its header, or a
// person's token, chosen by the run's tenant and actor on the context, in its header or its query parameter.
func (s *SignIn) Sign(request *http.Request) error {
	if s.declared.Kind == connections.SignInKey && s.declared.Path {
		return s.inPath(request)
	}
	if s.declared.Kind != connections.SignInPerson {
		header, value, err := s.Header(request.Context())
		request.Header.Set(header, value)
		return err
	}
	if s.tokens == nil {
		return fmt.Errorf("%w: connection %s signs in by a person and this guard holds no sign-ins; set %s and "+
			"run it live with a durable store", ErrSignIn, s.connection, "BAORI_MEMORY_KEY")
	}
	tenant, actor := ActorOf(request.Context())
	token, err := s.tokens.Token(request.Context(), s.connection, tenant, actor)
	if err != nil {
		return err
	}
	s.keep(token)
	if s.declared.Query != "" {
		query := request.URL.Query()
		query.Set(s.declared.Query, token)
		request.URL.RawQuery = query.Encode()
		return nil
	}
	request.Header.Set(headerAuthorization, "Bearer "+token)
	return nil
}

func (s *SignIn) keep(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.secrets[s.connection+" token "+strconv.Itoa(len(s.secrets))] = token
}

func (s *SignIn) person() bool {
	return s.declared.Kind == connections.SignInPerson && s.tokens != nil
}

// Renew asks custody once for a new token after the far side refused the one a person's call carried, under the
// context of the call, not that of the attempt that was refused.
func (s *SignIn) Renew(ctx context.Context, request *http.Request) error {
	used := strings.TrimPrefix(request.Header.Get(headerAuthorization), "Bearer ")
	if s.declared.Query != "" {
		used = request.URL.Query().Get(s.declared.Query)
	}
	tenant, actor := ActorOf(ctx)
	token, err := s.tokens.Renew(ctx, s.connection, tenant, actor, used)
	if err != nil {
		return err
	}
	s.keep(token)
	return nil
}

// Refuse gives the sign-in sentence for a person's call the far side refused again after its one renewal.
func (s *SignIn) Refuse(request *http.Request) error {
	tenant, actor := ActorOf(request.Context())
	return &refusal{err: s.tokens.Refuse(s.connection, tenant, actor)}
}

// refusal keeps custody's sentence as it is and is also a refused sign-in, so a source stops on it.
type refusal struct {
	err error
}

func (r *refusal) Error() string {
	return r.err.Error()
}

func (r *refusal) Unwrap() []error {
	return []error{r.err, ErrSignIn}
}

// Header gives the header name and value that sign one call in.
func (s *SignIn) Header(ctx context.Context) (string, string, error) {
	if s.declared.Kind == connections.SignInKey && s.declared.Basic {
		return headerAuthorization, "Basic " + basicAuth(s.settings), nil
	}
	if s.declared.Kind == connections.SignInKey {
		header, prefix := s.declared.Header, s.declared.Prefix
		if header == "" {
			header, prefix = headerAuthorization, "Bearer"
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
	return headerAuthorization, "Bearer " + token, nil
}

// inPath puts the prefix and the key as the call's first path segment; a key that could move the call is refused.
func (s *SignIn) inPath(request *http.Request) error {
	key := s.settings[settingKey]
	if !pathKey.MatchString(key) {
		return fmt.Errorf("%w: connection %s has a key that cannot go in the address. Check that it is the "+
			"whole key, with no space, slash or other mark", ErrSignIn, s.connection)
	}
	segment := "/" + s.declared.Prefix + key
	request.URL.Path = segment + request.URL.Path
	if request.URL.RawPath != "" {
		request.URL.RawPath = segment + request.URL.RawPath
	}
	return nil
}

// basicAuth is the key and the secret setting as HTTP basic auth sends them, base64 encoded.
func basicAuth(settings map[string]string) string {
	return base64.StdEncoding.EncodeToString([]byte(settings[settingKey] + ":" + settings[settingSecret]))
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
