// Package keys checks the api keys of .baori/keys.json. Only a SHA-256 hash of each key is stored; a presented key is
// hashed and compared in constant time, and its value never leaves this package: only the key's name travels.
package keys

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/schema"
)

// DevKey is the built-in dev key, public on purpose: accepted in fakes mode only, never in live mode. The contract's
// devKey holds the same string, kept so by a test.
const DevKey = "DEV_KEY"

// Operator is the permission that passes every /api/ route and starts every agent with an http or mcp route.
const Operator = "operator"

// PersonalData is the permission that shows, erases and corrects a subject. Operator never implies it: a key holds it
// only when its list names the exact word.
const PersonalData = "personal-data"

// A byte copy of packages/contract/schema/keys.json, because go:embed cannot reach outside this module.
//
//go:generate cp ../../../packages/contract/schema/keys.json keys.schema.json
//go:embed keys.schema.json
var contractSchema []byte

// ErrInvalid marks a keys file the guard will not read keys from; then no named key passes.
var ErrInvalid = errors.New("the keys file cannot be read")

// Key is one named key as the guard holds it: its hash, never its value.
type Key struct {
	Name        string    `json:"name"`
	Hash        string    `json:"hash"`
	Permissions []string  `json:"permissions"`
	Expires     time.Time `json:"expires,omitzero"`
}

// Holds says whether the key holds a permission exactly.
func (k Key) Holds(permission string) bool {
	for _, held := range k.Permissions {
		if held == permission {
			return true
		}
	}
	return false
}

// MayRun says whether the key may start an agent through a route in a group: the agent's own :run, the group's :*,
// or operator.
func (k Key) MayRun(agent, group string) bool {
	return k.Holds(Operator) || k.Holds(agent+":run") || (group != "" && k.Holds(group+":*"))
}

// MayHandlePersonalData says whether a caller may show, erase or correct a subject: a key holding personal-data, or the
// dev key in fakes mode. The dev key never holds it live, and operator never implies it.
func MayHandlePersonalData(key Key, dev, live bool) bool {
	return key.Holds(PersonalData) || (dev && !live)
}

type file struct {
	Keys []Key `json:"keys"`
}

// Store reads the keys file on every lookup, so a key made or revoked in another terminal holds on the very next call.
type Store struct {
	path string
	mu   sync.Mutex
	seen []byte
	keys []Key
}

// NewStore returns a store over a file. A store with no file holds no keys.
func NewStore(path string) *Store {
	return &Store{path: path}
}

// Hash is the SHA-256 of a key, as lowercase hex.
func Hash(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func (s *Store) current() ([]Key, error) {
	if s.path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if bytes.Equal(data, s.seen) {
		return s.keys, nil
	}
	parsed, err := parse(data)
	if err != nil {
		return nil, err
	}
	s.seen, s.keys = data, parsed
	return parsed, nil
}

func parse(data []byte) ([]Key, error) {
	compiled, err := schema.CompileWithFormats("", contractSchema)
	if err != nil {
		return nil, fmt.Errorf("%w: the guard's keys schema does not compile: %w", ErrInvalid, err)
	}
	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		return nil, fmt.Errorf("%w: it is not valid JSON: %w", ErrInvalid, err)
	}
	if problems := compiled.Validate(value); len(problems) > 0 {
		return nil, fmt.Errorf("%w: %s", ErrInvalid, problems[0].Named())
	}
	var read file
	if err := json.Unmarshal(data, &read); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return read.Keys, nil
}

// Lookup finds the key a value hashes to, comparing every stored hash in constant time. An expired key is not found:
// the caller cannot tell a wrong key from an expired one.
func (s *Store) Lookup(value string, now time.Time) (Key, bool, error) {
	stored, err := s.current()
	if err != nil {
		return Key{}, false, err
	}
	presented := []byte(Hash(value))
	var found Key
	matched := 0
	for _, key := range stored {
		equal := subtle.ConstantTimeCompare(presented, []byte(strings.ToLower(key.Hash)))
		if equal == 1 {
			found = key
		}
		matched |= equal
	}
	if matched == 0 || (!found.Expires.IsZero() && !now.Before(found.Expires)) {
		return Key{}, false, nil
	}
	return found, true, nil
}
