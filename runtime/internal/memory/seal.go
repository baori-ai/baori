package memory

import (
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

	"github.com/baori-ai/baori/runtime/internal/memory/wire"
)

// KeyEnv is the variable that holds the memory key in live mode: 32 bytes as 64 hex digits or as base64.
const KeyEnv = "BAORI_MEMORY_KEY"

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

// LiveKey reads the memory key of live mode from the environment through the seam it is given.
func LiveKey(getenv func(string) string) ([]byte, error) {
	text := strings.TrimSpace(getenv(KeyEnv))
	if text == "" {
		return nil, fmt.Errorf("%w is not set: set %s to 32 random bytes as 64 hex digits, since the guard seals "+
			"personal fields with it", ErrKey, KeyEnv)
	}
	if key, err := hex.DecodeString(text); err == nil && len(key) == keySize {
		return key, nil
	}
	if key, err := base64.StdEncoding.DecodeString(text); err == nil && len(key) == keySize {
		return key, nil
	}
	return nil, fmt.Errorf("%w in %s is not 32 bytes as 64 hex digits or as base64", ErrKey, KeyEnv)
}

// Sealer seals the personal fields of a record before a driver sees them and opens them after (ruling C). Each sealed
// value is bound to the tenant, the memory, the subject digest and the field name, so it cannot be moved to another.
type Sealer struct {
	aead   cipher.AEAD
	random io.Reader
}

// NewSealer makes a sealer with a 32 byte key and the source of each nonce.
func NewSealer(key []byte, random io.Reader) (*Sealer, error) {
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
	return &Sealer{aead: aead, random: random}, nil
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
	nonce := make([]byte, s.aead.NonceSize())
	if _, err := io.ReadFull(s.random, nonce); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(s.aead.Seal(nonce, nonce, plain, context)), nil
}

// OpenValue gives back a value SealValue sealed under the same context.
func (s *Sealer) OpenValue(text string, context []byte) (any, error) {
	data, err := base64.StdEncoding.DecodeString(text)
	if err != nil || len(data) < s.aead.NonceSize() {
		return nil, errors.New("not sealed text")
	}
	plain, err := s.aead.Open(nil, data[:s.aead.NonceSize()], data[s.aead.NonceSize():], context)
	if err != nil {
		return nil, err
	}
	var opened any
	err = json.Unmarshal(plain, &opened)
	return opened, err
}

func bound(key wire.Key, name string) []byte {
	return []byte(strings.Join([]string{key.Tenant, key.Memory, key.SubjectDigest, name}, "\x00"))
}
