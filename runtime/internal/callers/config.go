// Package callers checks who is calling with a signed token: a person a listed issuer signs for (the user kind) or an
// OAuth client carrying its person (the client kind). It reads .baori/signin.json, the issuers config/signin.ts names
// by env key, and checks each token through signing.VerifyJWT against the one key set the issuer is configured with.
// A person is the issuer's configured name and the subject, never an email. No token is ever kept, logged or part of
// an error.
package callers

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"time"
)

// Format is the sign-in config format this guard reads.
const Format = 1

// The kinds of caller an issuer may sign for.
const (
	KindUser   = "user"
	KindClient = "client"
)

// The issuer kinds: a generic OpenID Connect issuer, and Egret, the named issuer whose code is exchanged by a call
// signed with the connector key and whose answer is an identity statement for one environment.
const (
	IssuerOIDC  = "oidc"
	IssuerEgret = "egret"
)

// defaultPerson is the claim that names the person when an issuer names none.
const defaultPerson = "sub"

// ErrConfig marks a sign-in config the guard will not trust anyone from.
var ErrConfig = errors.New("the sign-in config cannot be read")

// File is .baori/signin.json as the build writes it: each value that names an address or an audience is an env key.
type File struct {
	Format  int                   `json:"format"`
	Issuers map[string]IssuerFile `json:"issuers"`
	Console *ConsoleFile          `json:"console,omitempty"`
}

// IssuerFile is one issuer as written: env keys for its issuer address, its key set address and its audience, the
// claim naming the person, the kinds it signs, the entry groups it may serve and its re-confirmation window.
type IssuerFile struct {
	Issuer    string   `json:"issuer"`
	JWKS      string   `json:"jwks"`
	Audience  string   `json:"audience,omitempty"`
	Person    string   `json:"person,omitempty"`
	Kinds     []string `json:"kinds"`
	Entries   []string `json:"entries"`
	Reconfirm int      `json:"reconfirm,omitempty"`
	Kind      string   `json:"kind,omitempty"`
}

// ConsoleFile is the console's own sign-in: the issuer it signs in with, env keys for the client and the endpoints,
// env keys for the one environment and the one company the sign-in is for, and the session bounds in seconds.
type ConsoleFile struct {
	Issuer          string `json:"issuer"`
	ClientID        string `json:"clientId"`
	ClientSecret    string `json:"clientSecret,omitempty"`
	Authorize       string `json:"authorize"`
	Token           string `json:"token"`
	Environment     string `json:"environment,omitempty"`
	Company         string `json:"company,omitempty"`
	PaneOrigin      string `json:"paneOrigin,omitempty"`
	IdleSeconds     int    `json:"idleSeconds,omitempty"`
	AbsoluteSeconds int    `json:"absoluteSeconds,omitempty"`
}

// Issuer is one issuer with its env values read.
type Issuer struct {
	Name      string
	URL       string
	JWKS      string
	Audience  string
	Person    string
	Kinds     []string
	Entries   []string
	Reconfirm time.Duration
	Kind      string
}

// Egret says the issuer is Egret, the named issuer of the brief-37 exchange.
func (i Issuer) Egret() bool {
	return i.Kind == IssuerEgret
}

// DefaultReconfirm is how long a sign-in vouches for a high-risk answer when its issuer names no window.
const DefaultReconfirm = 5 * time.Minute

// Window is how long a sign-in at this issuer vouches for a high-risk answer: its own window, or the default.
func (i Issuer) Window() time.Duration {
	if i.Reconfirm > 0 {
		return i.Reconfirm
	}
	return DefaultReconfirm
}

// The session bounds the console keeps when its config names none: a last-seen idle bound and an absolute bound.
const (
	DefaultIdle     = 60 * time.Minute
	DefaultAbsolute = 8 * time.Hour
)

// Console is the console sign-in with its env values read: the issuer, the client and endpoints, the one environment
// and one company the sign-in is for, and the idle and absolute session bounds.
type Console struct {
	Issuer       Issuer
	ClientID     string
	ClientSecret string
	Authorize    string
	Token        string
	Environment  string
	Company      string
	PaneOrigin   string
	Idle         time.Duration
	Absolute     time.Duration
}

// Config is the read sign-in config.
type Config struct {
	Issuers []Issuer
	Console *Console
}

// Load reads the sign-in config at a path and its env values. A missing file trusts no issuer.
func Load(path string, env func(string) string) (Config, error) {
	data, err := os.ReadFile(path) //nolint:gosec // the compiled config the guard was pointed at
	if errors.Is(err, os.ErrNotExist) || path == "" {
		return Config{}, nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("%w: %w", ErrConfig, err)
	}
	return Parse(data, env)
}

// Parse reads a sign-in config and its env values. An issuer whose address or key set is not set is left out, and a
// console naming an issuer that is not listed is refused.
func Parse(data []byte, env func(string) string) (Config, error) {
	var file File
	if err := json.Unmarshal(data, &file); err != nil || file.Format != Format {
		return Config{}, ErrConfig
	}
	var config Config
	for _, name := range slices.Sorted(maps.Keys(file.Issuers)) {
		if issuer, set := file.Issuers[name].read(name, env); set {
			config.Issuers = append(config.Issuers, issuer)
		}
	}
	if file.Console == nil {
		return config, nil
	}
	console, err := file.Console.read(config, env)
	if err != nil {
		return Config{}, err
	}
	config.Console = &console
	return config, nil
}

func (f IssuerFile) read(name string, env func(string) string) (Issuer, bool) {
	issuer := Issuer{
		Name: name, URL: env(f.Issuer), JWKS: env(f.JWKS), Person: f.Person, Kinds: slices.Clone(f.Kinds),
		Entries: slices.Clone(f.Entries), Reconfirm: time.Duration(f.Reconfirm) * time.Second, Kind: f.Kind,
	}
	if issuer.Kind == "" {
		issuer.Kind = IssuerOIDC
	}
	if f.Audience != "" {
		issuer.Audience = env(f.Audience)
	}
	if issuer.Person == "" {
		issuer.Person = defaultPerson
	}
	known := issuer.Kind == IssuerOIDC || issuer.Kind == IssuerEgret
	return issuer, known && issuer.URL != "" && strings.HasPrefix(issuer.JWKS, "https://")
}

func (f ConsoleFile) read(config Config, env func(string) string) (Console, error) {
	index := slices.IndexFunc(config.Issuers, func(i Issuer) bool { return i.Name == f.Issuer })
	if index < 0 || !slices.Contains(config.Issuers[index].Kinds, KindUser) {
		return Console{}, fmt.Errorf("%w: the console signs in with %s, which is not a user issuer that is set",
			ErrConfig, f.Issuer)
	}
	console := Console{
		Issuer: config.Issuers[index], ClientID: env(f.ClientID), Authorize: env(f.Authorize), Token: env(f.Token),
		ClientSecret: envIf(env, f.ClientSecret), Environment: envIf(env, f.Environment),
		Company: envIf(env, f.Company), PaneOrigin: envIf(env, f.PaneOrigin),
		Idle: secondsOr(f.IdleSeconds, DefaultIdle), Absolute: secondsOr(f.AbsoluteSeconds, DefaultAbsolute),
	}
	if console.Issuer.Egret() && console.ClientID == "" {
		console.ClientID = console.Environment
	}
	return console, console.valid()
}

// envIf reads the env value a key names, or an empty value when the key is not set.
func envIf(env func(string) string, key string) string {
	if key == "" {
		return ""
	}
	return env(key)
}

// secondsOr is a bound in seconds, or the default when none is set.
func secondsOr(seconds int, fallback time.Duration) time.Duration {
	if seconds > 0 {
		return time.Duration(seconds) * time.Second
	}
	return fallback
}

// valid refuses a console sign-in missing an endpoint, or the one environment and one company that scope it, so a
// console that would fail open across tenants is refused at load.
func (c Console) valid() error {
	if c.ClientID == "" || c.Authorize == "" || c.Token == "" {
		return fmt.Errorf("%w: the console sign-in's client id or an endpoint is not set", ErrConfig)
	}
	if c.Environment == "" || c.Company == "" {
		return fmt.Errorf("%w: the console sign-in names no environment and company to scope it to, so it "+
			"would fail open across tenants", ErrConfig)
	}
	return nil
}
