package drivers

import (
	"crypto/aes"
	"crypto/cipher"
	"errors"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/driver"
)

//nolint:gochecknoinits // FR-46: drivers register from init
func init() {
	driver.Register(AESGCM{})
	driver.Register(AESGCMUntagged{})
}

// AESGCM is aes-256-gcm, cipher id 0x01 in the sealed format: a 32-byte key, a 12-byte nonce and a 16-byte tag.
type AESGCM struct{}

// Name is the suite name.
func (AESGCM) Name() string { return "aes-256-gcm" }

// CipherID is the sealed-format cipher id.
func (AESGCM) CipherID() byte { return 0x01 }

// KeySize is 32 bytes.
func (AESGCM) KeySize() int { return 32 }

// NonceSize is 12 bytes.
func (AESGCM) NonceSize() int { return 12 }

// Seal seals plaintext and authenticates ad.
func (AESGCM) Seal(key, nonce, plaintext, ad []byte) ([]byte, error) {
	return gcmSeal(key, nonce, plaintext, ad)
}

// Open opens ciphertext and checks ad.
func (AESGCM) Open(key, nonce, ciphertext, ad []byte) ([]byte, error) {
	return gcmOpen(key, nonce, ciphertext, ad)
}

// AESGCMUntagged is aes-256-gcm-untagged: the same cipher for values sealed before the tagged format, read only
// while its stillAccepted entry is in date. Its cipher id 0x00 is reserved and never written into a header.
type AESGCMUntagged struct{ AESGCM }

// Name is the suite name of the older form.
func (AESGCMUntagged) Name() string { return "aes-256-gcm-untagged" }

// CipherID is the reserved 0x00: the older form has no header.
func (AESGCMUntagged) CipherID() byte { return 0x00 }

var (
	errAESKey   = errors.New("aes-256-gcm: the key is not a 32-byte AES-256 key")
	errAESNonce = errors.New("aes-256-gcm: the nonce is not 12 bytes")
	errAESOpen  = errors.New("aes-256-gcm: the value does not open with this key")
)

func gcm(key, nonce []byte) (cipher.AEAD, error) {
	if len(nonce) != 12 {
		return nil, errAESNonce
	}
	block, err := aes.NewCipher(key)
	if len(key) != 32 || err != nil {
		return nil, errAESKey
	}
	return cipher.NewGCM(block)
}

func gcmSeal(key, nonce, plaintext, ad []byte) ([]byte, error) {
	aead, err := gcm(key, nonce)
	if err != nil {
		return nil, err
	}
	return aead.Seal(nil, nonce, plaintext, ad), nil
}

func gcmOpen(key, nonce, ciphertext, ad []byte) ([]byte, error) {
	aead, err := gcm(key, nonce)
	if err != nil {
		return nil, err
	}
	plaintext, err := aead.Open(nil, nonce, ciphertext, ad)
	if err != nil {
		return nil, errAESOpen
	}
	return plaintext, nil
}
