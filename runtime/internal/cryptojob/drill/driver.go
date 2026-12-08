//go:build swapdrill

package drill

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha512"
	"errors"
	"io"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/driver"
)

// Name is the algorithm name of the drill driver, and CipherID its sealed-format cipher id.
const (
	Name     = "swap-drill"
	CipherID = 0xFE
	keySize  = 32
)

//nolint:gochecknoinits // FR-46: drivers register from init; this one only in a swapdrill build
func init() { driver.Register(Driver{}) }

// Driver is the swap-drill driver for every job.
type Driver struct{}

var errKey = errors.New("swap-drill: the key is not a swap-drill key")

// Name is the suite name.
func (Driver) Name() string { return Name }

// NewKey makes an Ed25519 key; the private encoding is the 32-byte seed.
func (Driver) NewKey(r io.Reader) (private, public []byte, err error) {
	if r == nil {
		r = rand.Reader
	}
	seed := make([]byte, ed25519.SeedSize)
	if _, err := io.ReadFull(r, seed); err != nil {
		return nil, nil, errors.New("swap-drill: cannot read a seed")
	}
	return seed, publicOf(seed), nil
}

// publicOf is the public half of an Ed25519 private key made from seed: its last 32 bytes.
func publicOf(seed []byte) []byte {
	return append([]byte(nil), ed25519.NewKeyFromSeed(seed)[ed25519.SeedSize:]...)
}

// Public gives the public key of a seed.
func (d Driver) Public(private []byte) ([]byte, error) {
	if len(private) != ed25519.SeedSize {
		return nil, errKey
	}
	return publicOf(private), nil
}

// Sign signs msg with the seed.
func (Driver) Sign(private, msg []byte) ([]byte, error) {
	if len(private) != ed25519.SeedSize {
		return nil, errKey
	}
	return ed25519.Sign(ed25519.NewKeyFromSeed(private), msg), nil
}

// Verify checks an Ed25519 signature.
func (d Driver) Verify(public, msg, sig []byte) error {
	if !d.Fits(public) || !ed25519.Verify(public, msg, sig) {
		return errors.New("swap-drill: the signature does not verify")
	}
	return nil
}

// Fits reports whether public is a raw Ed25519 public key.
func (Driver) Fits(public []byte) bool { return len(public) == ed25519.PublicKeySize }

// CipherID is the test-only FR-47 id.
func (Driver) CipherID() byte { return CipherID }

// KeySize is the AES-256 key size.
func (Driver) KeySize() int { return keySize }

// NonceSize is the GCM nonce size.
func (Driver) NonceSize() int { return 12 }

func aead(key []byte) (cipher.AEAD, error) {
	if len(key) != keySize {
		return nil, errKey
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, errKey
	}
	return cipher.NewGCM(block)
}

// Seal seals with AES-256-GCM.
func (Driver) Seal(key, nonce, plaintext, ad []byte) ([]byte, error) {
	a, err := aead(key)
	if err != nil {
		return nil, err
	}
	if len(nonce) != a.NonceSize() {
		return nil, errors.New("swap-drill: the nonce is the wrong size")
	}
	return a.Seal(nil, nonce, plaintext, ad), nil
}

// Open opens with AES-256-GCM.
func (Driver) Open(key, nonce, ciphertext, ad []byte) ([]byte, error) {
	a, err := aead(key)
	if err != nil {
		return nil, err
	}
	if len(nonce) != a.NonceSize() {
		return nil, errors.New("swap-drill: the nonce is the wrong size")
	}
	return a.Open(nil, nonce, ciphertext, ad)
}

// MAC is HMAC-SHA512.
func (Driver) MAC(key, msg []byte) []byte {
	m := hmac.New(sha512.New, key)
	m.Write(msg)
	return m.Sum(nil)
}

// Derive is HKDF-SHA512.
func (Driver) Derive(secret, salt []byte, info string, n int) ([]byte, error) {
	if len(secret) == 0 {
		return nil, errKey
	}
	return hkdf.Key(sha512.New, secret, salt, info, n)
}

// Digest is SHA-512.
func (Driver) Digest(msg []byte) []byte {
	sum := sha512.Sum512(msg)
	return sum[:]
}
