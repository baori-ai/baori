package memory

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"sync"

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

const keySize = 32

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

// Sealer seals the personal fields of a record before a driver sees them and opens them after (ruling C). Each sealed
// value is bound to the tenant, the memory, the subject digest and the field name, so it cannot be moved to another.
//
// A rotating sealer reads its keys on each use: it seals under the current key and opens under the current key, then
// the previous one, rebuilding a cipher only when its key changed.
type Sealer struct {
	random io.Reader
	keys   Rotation
	mu     sync.Mutex
	held   [2]keyed
}

// Rotation gives the current key and the previous one, nil when there is none.
type Rotation func() (current, previous []byte, err error)

type keyed struct {
	key  []byte
	aead cipher.AEAD
}

// NewSealer makes a sealer with a 32 byte key and the source of each nonce.
func NewSealer(key []byte, random io.Reader) (*Sealer, error) {
	return NewRotating(func() ([]byte, []byte, error) { return key, nil, nil }, random)
}

// NewRotating makes a sealer that reads its keys on each use, and checks them once now.
func NewRotating(keys Rotation, random io.Reader) (*Sealer, error) {
	s := &Sealer{random: random, keys: keys}
	if _, err := s.ciphers(); err != nil {
		return nil, err
	}
	return s, nil
}

// ciphers gives the cipher of the current key, then of the previous one when there is one.
func (s *Sealer) ciphers() ([]cipher.AEAD, error) {
	current, previous, err := s.keys()
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	found := []cipher.AEAD{}
	for at, key := range [][]byte{current, previous} {
		if key == nil && at > 0 {
			continue
		}
		if !bytes.Equal(s.held[at].key, key) || s.held[at].aead == nil {
			aead, err := aeadOf(key)
			if err != nil {
				return nil, err
			}
			s.held[at] = keyed{key: bytes.Clone(key), aead: aead}
		}
		found = append(found, s.held[at].aead)
	}
	return found, nil
}

func aeadOf(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err == nil && len(key) != keySize {
		err = errors.New("it is not 32 bytes")
	}
	if err != nil {
		return nil, fmt.Errorf("%w cannot be used: %w", ErrKey, err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("%w cannot be used: %w", ErrKey, err)
	}
	return aead, nil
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
func (s *Sealer) SealValue(value any, context []byte) (string, error) {
	plain, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	aeads, err := s.ciphers()
	if err != nil {
		return "", err
	}
	nonce := make([]byte, aeads[0].NonceSize())
	if _, err := io.ReadFull(s.random, nonce); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(aeads[0].Seal(nonce, nonce, plain, context)), nil
}

// OpenValue gives back a value SealValue sealed under the same context, under the current key or the previous one.
func (s *Sealer) OpenValue(text string, context []byte) (any, error) {
	aeads, err := s.ciphers()
	if err != nil {
		return nil, err
	}
	data, err := base64.StdEncoding.DecodeString(text)
	if err != nil || len(data) < aeads[0].NonceSize() {
		return nil, errors.New("not sealed text")
	}
	for _, aead := range aeads {
		plain, err := aead.Open(nil, data[:aead.NonceSize()], data[aead.NonceSize():], context)
		if err == nil {
			var opened any
			return opened, json.Unmarshal(plain, &opened)
		}
	}
	return nil, fmt.Errorf("%w opens it under neither the current nor the previous key", ErrKey)
}

func bound(key wire.Key, name string) []byte {
	return []byte(strings.Join([]string{key.Tenant, key.Memory, key.SubjectDigest, name}, "\x00"))
}
