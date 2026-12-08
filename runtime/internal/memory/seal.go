package memory

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/sealing"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
)

// KeyEnv is the variable that holds the memory key in live mode: 32 bytes as 64 hex digits or as base64.
const KeyEnv = "BAORI_MEMORY_KEY"

// PreviousKeyEnv holds the memory key before a rotation, so what was sealed under it still opens. Nothing is sealed
// under it.
const PreviousKeyEnv = "BAORI_MEMORY_KEY_PREVIOUS"

// OlderKeysEnv holds a comma separated list of memory keys older than the previous one. Subject show and erase digest
// the subject under each, so records written two or more rotations back are found. Nothing is sealed, opened or
// written under them.
const OlderKeysEnv = "BAORI_MEMORY_KEYS_OLDER"

// MaxOlderKeys bounds the list in OlderKeysEnv.
const MaxOlderKeys = 8

const (
	keySize   = 32
	nonceSize = 12
)

// ErrKey marks a memory key that cannot be used, or a sealed field that does not open under the key the guard holds.
var ErrKey = errors.New("the memory key")

// SessionKey is the key of a dev session: fresh random bytes the guard holds and never passes to the worker, so what
// a session seals is unreadable after it.
func SessionKey(random io.Reader) ([]byte, error) {
	key := make([]byte, keySize)
	if _, err := io.ReadFull(random, key); err != nil {
		return nil, fmt.Errorf("%w cannot be made: %w", ErrKey, err)
	}
	return key, nil
}

// LiveKey reads the memory key of live mode by name through the secrets reader it is given.
func LiveKey(secret func(string) string) ([]byte, error) {
	text := strings.TrimSpace(secret(KeyEnv))
	if text == "" {
		return nil, fmt.Errorf("%w is not set: set %s to 32 random bytes as 64 hex digits, since the guard seals "+
			"personal fields with it", ErrKey, KeyEnv)
	}
	return keyIn(text, KeyEnv)
}

// PreviousKey reads the memory key before a rotation through the secrets reader, nil when none is set.
func PreviousKey(secret func(string) string) ([]byte, error) {
	text := strings.TrimSpace(secret(PreviousKeyEnv))
	if text == "" {
		return nil, nil
	}
	return keyIn(text, PreviousKeyEnv)
}

// OlderKeys reads the list of keys older than the previous one through the secrets reader, nil when it is unset or
// empty. An entry that is not a key, or a list over MaxOlderKeys, is refused by position, never by value.
func OlderKeys(secret func(string) string) ([][]byte, error) {
	text := strings.TrimSpace(secret(OlderKeysEnv))
	if text == "" {
		return nil, nil
	}
	entries := strings.Split(text, ",")
	if len(entries) > MaxOlderKeys {
		return nil, fmt.Errorf("%w list in %s holds %d entries and the most is %d; remove the oldest entries",
			ErrKey, OlderKeysEnv, len(entries), MaxOlderKeys)
	}
	keys := make([][]byte, 0, len(entries))
	for i, entry := range entries {
		key, err := keyIn(strings.TrimSpace(entry), OlderKeysEnv)
		if err != nil {
			return nil, fmt.Errorf("%w; entry %d of the comma separated list is not a key, so fix or remove it", err, i+1)
		}
		keys = append(keys, key)
	}
	return keys, nil
}

func keyIn(text, name string) ([]byte, error) {
	if key, err := hex.DecodeString(text); err == nil && len(key) == keySize {
		return key, nil
	}
	if key, err := base64.StdEncoding.DecodeString(text); err == nil && len(key) == keySize {
		return key, nil
	}
	return nil, fmt.Errorf("%w in %s is not 32 bytes as 64 hex digits or as base64", ErrKey, name)
}

// LiveKeyID and PreviousKeyID are the key ids a sealed field names for the current and the previous memory key
// (FR-19). They are labels, never derived from the key.
const (
	LiveKeyID     cryptojob.KeyID = "s1:env-live"
	PreviousKeyID cryptojob.KeyID = "s1:env-previous"
)

// Sealer seals the personal fields of a record before a driver sees them and opens them after (ruling C). Each sealed
// value is bound to the tenant, the memory, the subject digest and the field name, so it cannot be moved to another.
// It seals through the sealing job, so each value starts with the published tag naming its cipher and key id.
//
// A rotating sealer reads its keys on each use: it seals under the current key and opens under the key a value
// names, the current or the previous one. A value sealed before the tag opens as legacy under the current key, then
// the previous one, and is sealed with a tag on its next write.
type Sealer struct {
	random io.Reader
	keys   Rotation
	// ring, when set, is the one ring the sealer seals and opens under: the key store's memory keys, each id naming
	// exactly the bytes stored under it.
	ring cryptojob.KeyRing
	// live and previous are the ids a rotating sealer names its two keys by.
	live, previous cryptojob.KeyID
}

// Rotation gives the current key and the previous one, nil when there is none.
type Rotation func() (current, previous []byte, err error)

// NewSealer makes a sealer with a 32 byte key and the source of randomness it checks before each seal.
func NewSealer(key []byte, random io.Reader) (*Sealer, error) {
	return NewRotating(func() ([]byte, []byte, error) { return key, nil, nil }, random)
}

// NewRotating makes a sealer that reads its keys on each use, and checks them once now.
func NewRotating(keys Rotation, random io.Reader) (*Sealer, error) {
	return NewRotatingAs(LiveKeyID, PreviousKeyID, keys, random)
}

// NewRotatingAs is NewRotating with the key ids its tags name, so a sealer whose keys are derived for another use (a
// run input, a sign-in) never names its bytes by the memory key's id: one material per key id.
func NewRotatingAs(live, previous cryptojob.KeyID, keys Rotation, random io.Reader) (*Sealer, error) {
	s := &Sealer{random: random, keys: keys, live: live, previous: previous}
	if _, err := s.rings(); err != nil {
		return nil, err
	}
	return s, nil
}

// NewKeyed makes a sealer over a ring of the key store (FR-45): it seals under the ring's current key and opens a
// tagged value under the key its tag names, a value sealed before the tag under the ring's legacy keys.
func NewKeyed(ring cryptojob.KeyRing, random io.Reader) *Sealer {
	return &Sealer{random: random, ring: ring}
}

// rings gives the ring of the current and previous keys under their ids, then, when there is a previous key, a ring
// that reads the live id as the previous key: a value sealed under the live key before the keys were rotated.
func (s *Sealer) rings() ([]cryptojob.KeyRing, error) {
	if s.ring != nil {
		return []cryptojob.KeyRing{s.ring}, nil
	}
	current, previous, err := s.keys()
	if err != nil {
		return nil, err
	}
	live, err := keyOf(s.live, current)
	if err != nil {
		return nil, err
	}
	if previous == nil {
		return []cryptojob.KeyRing{sealing.NewRing(live)}, nil
	}
	before, err := keyOf(s.previous, previous)
	if err != nil {
		return nil, err
	}
	rotated, err := keyOf(s.live, previous)
	if err != nil {
		return nil, err
	}
	return []cryptojob.KeyRing{sealing.NewRing(live, before), sealing.NewRing(rotated).WithLegacy()}, nil
}

func keyOf(id cryptojob.KeyID, material []byte) (cryptojob.SecretKey, error) {
	if len(material) != keySize {
		return nil, fmt.Errorf("%w cannot be used: it is not 32 bytes", ErrKey)
	}
	k, err := sealing.NewKey(id, material)
	if err != nil {
		return nil, fmt.Errorf("%w cannot be used: %w", ErrKey, err)
	}
	return k, nil
}

// Seal replaces each personal field of a body with its sealed text and names those fields on the envelope.
func (s *Sealer) Seal(body wire.Body, key wire.Key, personal map[string]bool) (wire.Body, error) {
	fields := maps.Clone(body.Fields)
	var sealed []string
	for name, value := range body.Fields {
		if !personal[name] {
			continue
		}
		text, err := s.SealValue(value, bound(key, name))
		if err != nil {
			return wire.Body{}, fmt.Errorf("the personal field %s cannot be sealed: %w", name, err)
		}
		fields[name] = text
		sealed = append(sealed, name)
	}
	slices.Sort(sealed)
	body.Fields = fields
	body.Envelope.Sealed = sealed
	return body, nil
}

// Open gives a body back with its sealed fields in clear. A field that does not open fails with a sentence naming
// only the subject digest: the key changed, and the record is kept rather than overwritten.
func (s *Sealer) Open(body wire.Body, key wire.Key) (wire.Body, error) {
	fields := maps.Clone(body.Fields)
	for _, name := range body.Envelope.Sealed {
		value, err := s.opened(fields[name], key, name)
		if err != nil {
			return wire.Body{}, fmt.Errorf("%w does not open the personal field %s of %s about %s %s: the key changed "+
				"since it was written, so the record is kept and not overwritten; restore the key it was sealed with",
				ErrKey, name, key.Memory, key.SubjectKind, key.SubjectDigest)
		}
		fields[name] = value
	}
	body.Fields = fields
	body.Envelope.Sealed = nil
	return body, nil
}

func (s *Sealer) opened(value any, key wire.Key, name string) (any, error) {
	text, _ := value.(string)
	return s.OpenValue(text, bound(key, name))
}

// SealValue seals any value as text, bound to the context given, so it opens only under the same key and context.
// The sealer first draws a nonce's worth from its random source, so a guard whose randomness fails refuses to seal.
func (s *Sealer) SealValue(value any, context []byte) (string, error) {
	plain, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	rings, err := s.rings()
	if err != nil {
		return "", err
	}
	if _, err := io.ReadFull(s.random, make([]byte, nonceSize)); err != nil {
		return "", err
	}
	sealed, err := sealing.Seal(rings[0], time.Now(), plain, context)
	if err != nil {
		return "", fmt.Errorf("%w cannot seal: %w", ErrKey, err)
	}
	return base64.StdEncoding.EncodeToString(sealed), nil
}

// OpenValue gives back a value SealValue sealed under the same context, under the key it names, or a value sealed
// before the tag under the current key or the previous one.
func (s *Sealer) OpenValue(text string, context []byte) (any, error) {
	rings, err := s.rings()
	if err != nil {
		return nil, err
	}
	data, err := base64.StdEncoding.DecodeString(text)
	if err != nil || len(data) < nonceSize {
		return nil, errors.New("not sealed text")
	}
	plain, _, err := sealing.Open(time.Now(), data, context, rings...)
	if err != nil {
		return nil, fmt.Errorf("%w opens it under neither the current nor the previous key: %w", ErrKey, err)
	}
	var opened any
	return opened, json.Unmarshal(plain, &opened)
}

func bound(key wire.Key, name string) []byte {
	return []byte(strings.Join([]string{key.Tenant, key.Memory, key.SubjectDigest, name}, "\x00"))
}
