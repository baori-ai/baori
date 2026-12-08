// Package drivers holds the release build's crypto drivers (FR-46). Each one wraps Go's crypto packages for one
// algorithm name the crypto suite uses and registers itself from its init function. A driver never keeps a key
// between calls and never prints one; its errors name the algorithm only.
package drivers

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"errors"
	"io"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/driver"
)

//nolint:gochecknoinits // FR-46: drivers register from init
func init() { driver.Register(ECDSAP256{}) }

// ECDSAP256 is ecdsa-p256-sha256: ECDSA on P-256 over SHA-256, ASN.1 DER signatures. The private encoding is
// PKCS#8 DER and the public encoding SPKI DER.
type ECDSAP256 struct{}

var errNotECDSAP256 = errors.New("ecdsa-p256-sha256: the key is not an ECDSA P-256 key")

// Name is the suite name.
func (ECDSAP256) Name() string { return "ecdsa-p256-sha256" }

// NewKey makes a P-256 key pair.
func (ECDSAP256) NewKey(r io.Reader) (private, public []byte, err error) {
	if r == nil {
		r = rand.Reader
	}
	k, err := ecdsa.GenerateKey(elliptic.P256(), r)
	if err != nil {
		return nil, nil, errors.New("ecdsa-p256-sha256: cannot make a key")
	}
	private, errPrivate := x509.MarshalPKCS8PrivateKey(k)
	public, errPublic := x509.MarshalPKIXPublicKey(&k.PublicKey)
	if err := errors.Join(errPrivate, errPublic); err != nil {
		return nil, nil, errors.New("ecdsa-p256-sha256: cannot encode the key")
	}
	return private, public, nil
}

// Sign signs SHA-256(msg) with a PKCS#8 P-256 key.
func (ECDSAP256) Sign(private, msg []byte) ([]byte, error) {
	k, err := ecdsaPrivate(private)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(msg)
	return ecdsa.SignASN1(rand.Reader, k, sum[:])
}

func ecdsaPrivate(private []byte) (*ecdsa.PrivateKey, error) {
	parsed, err := x509.ParsePKCS8PrivateKey(private)
	if err != nil {
		return nil, errNotECDSAP256
	}
	k, ok := parsed.(*ecdsa.PrivateKey)
	if !ok || k.Curve != elliptic.P256() {
		return nil, errNotECDSAP256
	}
	return k, nil
}

// Verify checks an ASN.1 DER signature over SHA-256(msg) with an SPKI P-256 key.
func (ECDSAP256) Verify(public, msg, sig []byte) error {
	k, ok := ecdsaPublic(public)
	if !ok {
		return errNotECDSAP256
	}
	sum := sha256.Sum256(msg)
	if !ecdsa.VerifyASN1(k, sum[:], sig) {
		return errors.New("ecdsa-p256-sha256: the signature does not verify")
	}
	return nil
}

// Fits reports whether public is an SPKI DER P-256 key.
func (ECDSAP256) Fits(public []byte) bool {
	_, ok := ecdsaPublic(public)
	return ok
}

// Public returns the SPKI DER public key of a PKCS#8 private key.
func (ECDSAP256) Public(private []byte) ([]byte, error) {
	k, err := ecdsaPrivate(private)
	if err != nil {
		return nil, err
	}
	return x509.MarshalPKIXPublicKey(&k.PublicKey)
}

func ecdsaPublic(public []byte) (*ecdsa.PublicKey, bool) {
	parsed, err := x509.ParsePKIXPublicKey(public)
	if err != nil {
		return nil, false
	}
	k, ok := parsed.(*ecdsa.PublicKey)
	return k, ok && k.Curve == elliptic.P256()
}
