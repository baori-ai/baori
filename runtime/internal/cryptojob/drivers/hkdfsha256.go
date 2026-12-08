package drivers

import (
	"crypto/hkdf"
	"crypto/sha256"
	"errors"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/driver"
)

//nolint:gochecknoinits // FR-46: drivers register from init
func init() { driver.Register(HKDFSHA256{}) }

// HKDFSHA256 is hkdf-sha256 (RFC 5869) through crypto/hkdf.
type HKDFSHA256 struct{}

// Name is the suite name.
func (HKDFSHA256) Name() string { return "hkdf-sha256" }

// Derive returns n bytes of HKDF-SHA256(secret, salt, info). An empty secret or an n outside 1..8160 is refused.
func (HKDFSHA256) Derive(secret, salt []byte, info string, n int) ([]byte, error) {
	if len(secret) == 0 {
		return nil, errors.New("hkdf-sha256: the secret is empty")
	}
	if n <= 0 || n > 255*sha256.Size {
		return nil, errors.New("hkdf-sha256: the length is outside 1 to 8160 bytes")
	}
	return hkdf.Key(sha256.New, secret, salt, info, n)
}
