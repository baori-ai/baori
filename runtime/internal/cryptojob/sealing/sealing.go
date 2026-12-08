// Package sealing is what the three sealing sites (memory fields, mail confirmation links and held test messages) use
// to seal and open values through the sealing job (FR-9, FR-47). A sealed value starts with the published tag
// (packages/contract/crypto/sealed-format.md): magic, format version, cipher id and key id, then the nonce and the
// ciphertext. The caller's binding (tenant, memory, subject digest, field name, or a held message id) is the context,
// authenticated together with the tag, so a value moved to another tenant or field does not open.
//
// A Ring holds the keys a site has: the current one it seals with, the others it may open with by id, and the keys an
// older untagged value is tried against (legacy.go). The cipher is the one the crypto suite names; nothing here names
// an algorithm of its own.
package sealing

import (
	"errors"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/driver"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
)

// ErrKey refuses key material the suite's sealing cipher cannot use.
var ErrKey = errors.New("the sealing key cannot be used")

// Ring is a cryptojob.KeyRing over the keys one sealing site holds.
type Ring struct {
	current cryptojob.SecretKey
	byID    map[cryptojob.KeyID]cryptojob.SecretKey
	legacy  []cryptojob.SecretKey
}

// NewKey wraps key material under id for the suite's sealing cipher. The id is a label the site chooses (never
// derived from the material); the material must be the size the cipher needs.
func NewKey(id cryptojob.KeyID, material []byte) (cryptojob.SecretKey, error) {
	s, err := suite.Load()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrKey, err)
	}
	cipher := s.Sealing.Cipher
	d, ok := driver.Lookup(cipher)
	sd, sealer := d.(driver.SealDriver)
	if !ok || !sealer {
		return nil, fmt.Errorf("%w: the suite names %s for sealing, which this build cannot seal with", ErrKey, cipher)
	}
	if len(material) != sd.KeySize() {
		return nil, fmt.Errorf("%w: key %s is %d bytes and %s needs %d", ErrKey, id, len(material), cipher, sd.KeySize())
	}
	k, err := cryptojob.NewSecretKey(id, cipher, material)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrKey, err)
	}
	return k, nil
}

// NewRing makes a ring that seals under current and opens under current or any of others by id. The first key with
// an id wins. Untagged values are tried against current, then others, in order, unless WithLegacy says otherwise.
func NewRing(current cryptojob.SecretKey, others ...cryptojob.SecretKey) *Ring {
	r := &Ring{current: current, byID: map[cryptojob.KeyID]cryptojob.SecretKey{}}
	for _, k := range append([]cryptojob.SecretKey{current}, others...) {
		if k == nil {
			continue
		}
		if _, held := r.byID[k.ID()]; !held {
			r.byID[k.ID()] = k
		}
		r.legacy = append(r.legacy, k)
	}
	return r
}

// Current gives the key to seal with.
func (r *Ring) Current(time.Time) (cryptojob.SecretKey, error) {
	if r == nil || r.current == nil {
		return nil, cryptojob.ErrKeyNotFound
	}
	return r.current, nil
}

// ByID gives the key a tagged value names.
func (r *Ring) ByID(id cryptojob.KeyID) (cryptojob.SecretKey, error) {
	if r != nil {
		if k, ok := r.byID[id]; ok {
			return k, nil
		}
	}
	return nil, cryptojob.ErrKeyNotFound
}

// Seal seals plaintext under the ring's current key, in the tagged format, bound to context.
func Seal(ring cryptojob.KeyRing, now time.Time, plaintext, context []byte) ([]byte, error) {
	return cryptojob.Seal(ring, now, plaintext, context)
}

// Open opens a sealed value bound to context with the first ring that opens it. A value only a later ring opens is
// stale, so the caller seals it again on its next write. When none opens it, the first ring's refusal is returned:
// an unknown cipher id is refused there, never tried further.
func Open(now time.Time, sealed, context []byte, rings ...cryptojob.KeyRing) ([]byte, cryptojob.Opened, error) {
	var first error
	for at, ring := range rings {
		plaintext, opened, err := cryptojob.Open(ring, now, sealed, context)
		if err == nil {
			opened.Stale = opened.Stale || at > 0
			return plaintext, opened, nil
		}
		if first == nil {
			first = err
		}
		if errors.Is(err, cryptojob.ErrUnknownCipher) && Tagged(sealed) {
			break
		}
	}
	if first == nil {
		first = cryptojob.ErrKeyNotFound
	}
	return nil, cryptojob.Opened{}, first
}
