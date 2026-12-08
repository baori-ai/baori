// Package signin is the guard's hosted OAuth sign-in for connector package connections: the personal link, the
// authorization code flow with PKCE, token custody sealed in the store, refresh under a lock, and withdrawal. The guard
// holds every token; nothing here hands one to the worker, an event, a log or a sentence.
package signin

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// LinkLife is how long a personal sign-in link and a pending sign-in live.
const LinkLife = 10 * time.Minute

// SealKeyID is the key id a sign-in's sealed values name. Their key is derived from the memory key for sign-ins, so it
// never shares the memory key's id (one material per key id).
const SealKeyID cryptojob.KeyID = "s1:signin-live"

// The paths the guard serves the pages at.
const (
	StartPath    = "/sign-in/start"
	BackPath     = "/sign-in/back"
	WithdrawPath = "/sign-in/withdraw"
	PickerPath   = "/sign-in/picker"
)

// ErrNeedsSignIn marks a call refused because its person has not signed in, or must sign in again.
var ErrNeedsSignIn = errors.New("the connection needs a sign-in")

// ErrTryAgain marks a call refused because the vendor could not be reached to renew its token.
var ErrTryAgain = errors.New("the vendor could not renew the sign-in")

// Event is one sign-in, refresh failure or withdrawal: who acted, whose sign-in it was and when. Never a token.
type Event struct {
	Kind       string    `json:"kind"`
	Connection string    `json:"connection"`
	Tenant     string    `json:"tenant"`
	Who        string    `json:"who"`
	Whose      string    `json:"whose"`
	At         time.Time `json:"at"`
	Reason     string    `json:"reason,omitempty"`
}

// Config is what the sign-in service needs from the guard.
type Config struct {
	Table   *connections.Table
	Store   store.SignIns
	Key     []byte
	Env     func(string) string
	Network func(connection string) http.RoundTripper
	Public  string
	Now     func() time.Time
	Random  io.Reader
	Record  func(Event)
	// Tenant is the tenant the guard serves its sign-in pages for, the installation's one tenant when it is empty.
	Tenant string
	// Fakes completes a sign-in on the guard page with no vendor, client id or token, as Play and the demo do.
	Fakes bool
}

// Service runs the hosted flow and keeps the tokens.
type Service struct {
	cfg    Config
	sealer *memory.Sealer
	holder string
	limits *limiter
	locks  rowLocks
}

// New makes the service. The key is the guard's sign-in key, from memory.Derive.
func New(cfg Config) (*Service, error) {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Random == nil {
		cfg.Random = rand.Reader
	}
	if cfg.Tenant == "" {
		cfg.Tenant = memory.DefaultTenant
	}
	if cfg.Record == nil {
		cfg.Record = func(Event) {}
	}
	if cfg.Env == nil {
		cfg.Env = func(string) string { return "" }
	}
	cfg.Public = strings.TrimSuffix(cfg.Public, "/")
	sealer, err := memory.NewRotatingAs(SealKeyID, "", func() ([]byte, []byte, error) { return cfg.Key, nil, nil },
		cfg.Random)
	if err != nil {
		return nil, err
	}
	holder, err := RandomText(cfg.Random, 12)
	if err != nil {
		return nil, err
	}
	return &Service{cfg: cfg, sealer: sealer, holder: holder, limits: newLimiter()}, nil
}

// RandomText is size random bytes as base64url, for a state, a nonce, a PKCE verifier or a session id.
func RandomText(random io.Reader, size int) (string, error) {
	raw := make([]byte, size)
	if _, err := io.ReadFull(random, raw); err != nil {
		return "", fmt.Errorf("the guard could not make a random value: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func digest(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

// RedirectAddress is the address to register with the vendor, from the public address only.
func (s *Service) RedirectAddress() string {
	return s.cfg.Public + BackPath
}

func (s *Service) signIn(connection string) (connections.SignIn, bool) {
	held := s.cfg.Table.Connections[connection]
	if held.SignIn == nil || held.SignIn.Kind != connections.SignInPerson {
		return connections.SignIn{}, false
	}
	return *held.SignIn, true
}

// NoSignIn refuses a connection that has no person sign-in.
type NoSignIn struct {
	Connection string
}

// Error gives the sentence.
func (e *NoSignIn) Error() string {
	return "connection " + e.Connection + " has no person sign-in, so there is nothing to sign in to"
}

// EndUser says whether a connection keeps one sign-in per person.
func (s *Service) EndUser(connection string) bool {
	return s.cfg.Table.Connections[connection].EndUser
}

// MintLink makes a single-use personal sign-in link for one tenant, actor and connection, alive for LinkLife. An
// installation sign-in is minted for store.InstallationActor.
func (s *Service) MintLink(connection, tenant, actor string) (string, error) {
	if _, ok := s.signIn(connection); !ok {
		return "", &NoSignIn{Connection: connection}
	}
	if !s.EndUser(connection) {
		actor = store.InstallationActor
	}
	if actor == "" {
		return "", noPerson(connection)
	}
	value, err := RandomText(s.cfg.Random, 24)
	if err != nil {
		return "", err
	}
	err = s.cfg.Store.SavePending(store.Pending{
		Kind: store.PendingLink, Digest: digest(value), Connection: connection, Tenant: tenant, Actor: actor,
		ExpiresAt: s.cfg.Now().Add(LinkLife),
	})
	if err != nil {
		return "", err
	}
	return s.cfg.Public + StartPath + "?link=" + value, nil
}

func (s *Service) record(kind string, row rowKey, who, reason string) {
	s.cfg.Record(Event{
		Kind: kind, Connection: row.connection, Tenant: row.tenant, Who: who, Whose: row.actor, At: s.cfg.Now(),
		Reason: reason,
	})
}

type rowKey struct {
	connection, tenant, actor string
}

func (r rowKey) bound() []byte {
	return []byte("baori sign-in\x00" + r.connection + "\x00" + r.tenant + "\x00" + r.actor)
}
