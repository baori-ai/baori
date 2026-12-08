package cryptojob

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/mldsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"regexp"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
)

// The signing algorithm names the key types read. The suite names which one each job uses.
const (
	AlgECDSAP256 = "ecdsa-p256-sha256"
	AlgMLDSA65   = "ml-dsa-65"
)

// KeyID names a key. Public keys get "k1:" ids derived from the public key (PublicKeyID); secret keys get ids the
// key store assigns, never derived from the secret, of 1..32 ASCII bytes.
type KeyID string

var secretIDPattern = regexp.MustCompile(`^[A-Za-z0-9:._-]{1,32}$`)

// PublicKeyID is "k1:" and the lowercase hex of the first 16 bytes of SHA-256(alg || 0x00 || public), where public
// is SPKI DER for ECDSA and the raw 1952-byte FIPS 204 encoding for ML-DSA-65.
func PublicKeyID(alg string, public []byte) KeyID {
	h := sha256.New()
	h.Write([]byte(alg))
	h.Write([]byte{0})
	h.Write(public)
	return KeyID("k1:" + hex.EncodeToString(h.Sum(nil)[:16]))
}

// PublicKey is a public key record. Printing it shows only its id and algorithm.
type PublicKey struct {
	ID         KeyID
	Algorithm  string
	Generation string
	Bytes      []byte
	ValidFrom  time.Time
	ValidTo    *time.Time
}

// PrivateKey is a signing key. Its implementations print only the key id and algorithm.
type PrivateKey interface {
	ID() KeyID
	Algorithm() string
	Generation() string
	Public() PublicKey
}

// SecretKey is a symmetric key for sealing, mac, keyed digest or kdf. Its implementations print only the key id
// and algorithm.
type SecretKey interface {
	ID() KeyID
	Algorithm() string
}

// label is what every key type prints.
func label(id KeyID, alg string) string { return fmt.Sprintf("key %s (%s)", id, alg) }

type shown struct {
	ID        KeyID  `json:"kid"`
	Algorithm string `json:"alg"`
}

func (k PublicKey) String() string                { return label(k.ID, k.Algorithm) }
func (k PublicKey) GoString() string              { return k.String() }
func (k PublicKey) Format(f fmt.State, _ rune)    { _, _ = f.Write([]byte(k.String())) }
func (k PublicKey) MarshalJSON() ([]byte, error)  { return json.Marshal(shown{k.ID, k.Algorithm}) }
func (k *ecdsaKey) String() string                { return label(k.public.ID, k.public.Algorithm) }
func (k *ecdsaKey) GoString() string              { return k.String() }
func (k *ecdsaKey) Format(f fmt.State, _ rune)    { _, _ = f.Write([]byte(k.String())) }
func (k *ecdsaKey) MarshalJSON() ([]byte, error)  { return json.Marshal(shown{k.ID(), k.Algorithm()}) }
func (k *secretKey) String() string               { return label(k.id, k.alg) }
func (k *secretKey) GoString() string             { return k.String() }
func (k *secretKey) Format(f fmt.State, _ rune)   { _, _ = f.Write([]byte(k.String())) }
func (k *secretKey) MarshalJSON() ([]byte, error) { return json.Marshal(shown{k.id, k.alg}) }

// secretKey holds symmetric key material. Only the drivers, through jobs.go, read material.
type secretKey struct {
	id       KeyID
	alg      string
	material []byte
}

func (k *secretKey) ID() KeyID         { return k.id }
func (k *secretKey) Algorithm() string { return k.alg }

// RawSecret wraps derived bytes (a MAC or KDF key made from another secret) as a secret key with id "raw".
func RawSecret(b []byte) SecretKey {
	return &secretKey{id: "raw", alg: "raw", material: append([]byte(nil), b...)}
}

// NewSecretKey wraps stored symmetric key material under the id the key store assigned. The id must be 1..32
// bytes of [A-Za-z0-9:._-], because it is written into the sealed value header.
func NewSecretKey(id KeyID, alg string, material []byte) (SecretKey, error) {
	if !secretIDPattern.MatchString(string(id)) {
		return nil, refuse(suite.JobSeal, "", ErrWrongKey,
			"a secret key id must be 1 to 32 characters of letters, digits and :._-")
	}
	return &secretKey{id: id, alg: alg, material: append([]byte(nil), material...)}, nil
}

// ecdsaKey is an ECDSA P-256 signing key.
type ecdsaKey struct {
	key    *ecdsa.PrivateKey
	public PublicKey
}

func (k *ecdsaKey) ID() KeyID          { return k.public.ID }
func (k *ecdsaKey) Algorithm() string  { return k.public.Algorithm }
func (k *ecdsaKey) Generation() string { return k.public.Generation }
func (k *ecdsaKey) Public() PublicKey  { return k.public }

// FromECDSA adapts an existing ECDSA P-256 key, such as a signer helper's, to a PrivateKey.
func FromECDSA(k *ecdsa.PrivateKey, generation string) PrivateKey {
	return &ecdsaKey{key: k, public: FromECDSAPublic(&k.PublicKey, generation)}
}

// FromECDSAPublic adapts an ECDSA P-256 public key to a PublicKey, its id over its SPKI DER.
func FromECDSAPublic(k *ecdsa.PublicKey, generation string) PublicKey {
	der, err := x509.MarshalPKIXPublicKey(k)
	if err != nil {
		der = nil
	}
	return PublicKey{ID: PublicKeyID(AlgECDSAP256, der), Algorithm: AlgECDSAP256, Generation: generation, Bytes: der}
}

// FromPublic adapts a public key held as a crypto.PublicKey, such as a certificate's, to a PublicKey. It reports false
// when the key is not an ECDSA P-256 key.
func FromPublic(k crypto.PublicKey, generation string) (PublicKey, bool) {
	public, ok := k.(*ecdsa.PublicKey)
	if !ok {
		return PublicKey{}, false
	}
	return FromECDSAPublic(public, generation), true
}

// ParsePublicPEM reads a PEM "PUBLIC KEY" block holding an ECDSA P-256 SPKI.
func ParsePublicPEM(b []byte, generation string) (PublicKey, error) {
	block, _ := pem.Decode(b)
	if block == nil || block.Type != "PUBLIC KEY" {
		return PublicKey{}, refuse(suite.JobSignLongLived, "", ErrWrongKey,
			"the key is not a PEM PUBLIC KEY block; give the SPKI PEM")
	}
	return ParsePublic(AlgECDSAP256, block.Bytes, generation)
}

// ParsePublic reads a public key of alg: SPKI DER for ECDSA P-256, the raw 1952-byte encoding for ML-DSA-65.
func ParsePublic(alg string, b []byte, generation string) (PublicKey, error) {
	wrong := func(reason string, err error) (PublicKey, error) {
		return PublicKey{}, refuse(suite.JobSignLongLived, "", err, reason)
	}
	switch alg {
	case AlgECDSAP256:
		parsed, err := x509.ParsePKIXPublicKey(b)
		if err != nil {
			return wrong("the ecdsa-p256-sha256 key is not SPKI DER; give the SPKI encoding", ErrWrongKey)
		}
		k, ok := parsed.(*ecdsa.PublicKey)
		if !ok || k.Curve != elliptic.P256() {
			return wrong("the key is not an ECDSA P-256 key; give a P-256 key", ErrWrongKey)
		}
	case AlgMLDSA65:
		if _, err := mldsa.NewPublicKey(mldsa.MLDSA65(), b); err != nil {
			return wrong("the ml-dsa-65 key is not the raw 1952-byte encoding; give the raw key", ErrWrongKey)
		}
	default:
		return wrong("the algorithm "+alg+" is not a signing algorithm this build knows; use one the suite names",
			ErrUnknownAlgorithm)
	}
	public := append([]byte(nil), b...)
	return PublicKey{ID: PublicKeyID(alg, public), Algorithm: alg, Generation: generation, Bytes: public}, nil
}
