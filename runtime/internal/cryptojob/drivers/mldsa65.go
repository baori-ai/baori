package drivers

import (
	"crypto/mldsa"
	"crypto/rand"
	"errors"
	"io"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/driver"
)

//nolint:gochecknoinits // FR-46: drivers register from init
func init() { driver.Register(MLDSA65{}) }

// MLDSA65 is ml-dsa-65: pure ML-DSA-65 (FIPS 204) with an empty context string. The private encoding is the
// 32-byte seed and the public encoding the raw 1952-byte key.
type MLDSA65 struct{}

var errNotMLDSA65 = errors.New("ml-dsa-65: the key is not an ML-DSA-65 key")

// Name is the suite name.
func (MLDSA65) Name() string { return "ml-dsa-65" }

// NewKey reads a 32-byte seed from r and makes the key pair from it.
func (MLDSA65) NewKey(r io.Reader) (private, public []byte, err error) {
	if r == nil {
		r = rand.Reader
	}
	seed := make([]byte, mldsa.PrivateKeySize)
	_, errRead := io.ReadFull(r, seed)
	k, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), seed)
	if errRead != nil || err != nil {
		return nil, nil, errors.New("ml-dsa-65: cannot make a key from the random source")
	}
	return k.Bytes(), k.PublicKey().Bytes(), nil
}

// Sign signs msg directly with an empty context.
func (MLDSA65) Sign(private, msg []byte) ([]byte, error) {
	k, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), private)
	if err != nil {
		return nil, errNotMLDSA65
	}
	return k.Sign(nil, msg, &mldsa.Options{})
}

// Verify checks a signature with an empty context.
func (MLDSA65) Verify(public, msg, sig []byte) error {
	k, err := mldsa.NewPublicKey(mldsa.MLDSA65(), public)
	if err != nil {
		return errNotMLDSA65
	}
	if mldsa.Verify(k, msg, sig, &mldsa.Options{}) != nil {
		return errors.New("ml-dsa-65: the signature does not verify")
	}
	return nil
}

// Fits reports whether public is a raw ML-DSA-65 public key.
func (MLDSA65) Fits(public []byte) bool {
	_, err := mldsa.NewPublicKey(mldsa.MLDSA65(), public)
	return err == nil
}

// Public returns the raw public key of a seed.
func (MLDSA65) Public(private []byte) ([]byte, error) {
	k, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), private)
	if err != nil {
		return nil, errNotMLDSA65
	}
	return k.PublicKey().Bytes(), nil
}
