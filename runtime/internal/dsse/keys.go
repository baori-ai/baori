package dsse

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/twolock"
)

// minRSABits is the smallest RSA modulus a key set trusts.
const minRSABits = 2048

// SchemeMLDSA65 is ML-DSA-65, the second lock of a long-lived signature (FR-48, D170). Only a lock key, a key record
// of one generation, carries it: no customer-held key signs with it, so it is not a scheme of common.json.
const SchemeMLDSA65 Scheme = "ml-dsa-65"

// NewKeySet builds the set of trusted keys. A key that is not a P-256 ECDSA key or an RSA key of at least 2048 bits,
// a key whose type does not fit its declared scheme, an unknown scheme or a keyid named twice refuses the whole set
// with unsupported-key.
//
// A set of lock keys (each Key.Public a cryptojob.PublicKey, see LockKey) is a two-lock set: every check under it
// follows the two-lock rule of cryptojob/twolock, never the one-signature rule. A lock key must name its generation,
// its keyid must be its public key's id and its scheme its algorithm. A lock key of an algorithm this build does not
// know is kept, so the envelope it signs is refused instead of the key being skipped. Lock keys and plain keys never
// share a set.
func NewKeySet(keys ...Key) (*KeySet, error) {
	set := &KeySet{keys: make(map[string]Key, len(keys))}
	locks := 0
	for _, key := range keys {
		lock, isLock := key.Public.(cryptojob.PublicKey)
		if isLock {
			locks++
		}
		if _, dup := set.keys[key.ID]; dup || !trusted(key, lock, isLock) {
			return nil, Refuse(CodeUnsupportedKey)
		}
		set.keys[key.ID] = key
	}
	if locks != 0 && locks != len(keys) {
		return nil, Refuse(CodeUnsupportedKey)
	}
	return set, nil
}

// trusted says whether one key may enter a key set: a plain key that fits its scheme, or a lock key whose id, scheme
// and generation are the ones its key record gives.
func trusted(key Key, lock cryptojob.PublicKey, isLock bool) bool {
	if !isLock {
		return Fits(key.Public, key.Scheme)
	}
	known := lock.Algorithm == cryptojob.AlgECDSAP256 || lock.Algorithm == cryptojob.AlgMLDSA65
	return lock.Generation != "" && key.ID == string(lock.ID) && key.Scheme == Scheme(lock.Algorithm) &&
		(!known || fitsLock(lock, key.Scheme))
}

// LockKey is the key entry of one lock key. Its keyid, scheme and generation come from the key record behind k,
// never from an envelope or its label.
func LockKey(k cryptojob.PublicKey) Key {
	return Key{ID: string(k.ID), Scheme: Scheme(k.Algorithm), Public: k}
}

// LockKeySet builds a two-lock key set from key records (FR-48). Records twolock.KeysOf refuses (a kid that is not
// the id of its key, a key named twice, a missing generation or a bad date) refuse the whole set with
// unsupported-key, as does an empty list.
func LockKeySet(records []twolock.KeyRecord) (*KeySet, error) {
	keys, err := twolock.KeysOf(records)
	if err != nil || len(keys) == 0 {
		return nil, Refuse(CodeUnsupportedKey)
	}
	entries := make([]Key, 0, len(keys))
	for _, k := range keys {
		entries = append(entries, LockKey(k))
	}
	return NewKeySet(entries...)
}

// ByID resolves a keyid to its lock key, so a two-lock set is a twolock.KeySet. A plain key is never a lock key.
func (s *KeySet) ByID(id cryptojob.KeyID) (cryptojob.PublicKey, bool) {
	key, ok := s.lookup(string(id))
	if !ok {
		return cryptojob.PublicKey{}, false
	}
	lock, ok := key.Public.(cryptojob.PublicKey)
	return lock, ok
}

// locked says whether the set is a two-lock set.
func (s *KeySet) locked() bool {
	if s == nil {
		return false
	}
	for _, key := range s.keys {
		_, ok := key.Public.(cryptojob.PublicKey)
		return ok
	}
	return false
}

// KeyFromPEM reads one PKIX "PUBLIC KEY" PEM block into a key entry with its declared scheme. Anything else, or a key
// that does not fit the scheme, is unsupported-key; the refusal never repeats the key.
func KeyFromPEM(id string, scheme Scheme, pemBytes []byte) (Key, error) {
	block, rest := pem.Decode(pemBytes)
	if block == nil || block.Type != "PUBLIC KEY" || len(bytes.TrimSpace(rest)) != 0 {
		return Key{}, Refuse(CodeUnsupportedKey)
	}
	public, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil || !Fits(public, scheme) {
		return Key{}, Refuse(CodeUnsupportedKey)
	}
	return Key{ID: id, Scheme: scheme, Public: public}, nil
}

// SchemeOfAlgorithm returns the signature scheme of a trust-policy key algorithm label, and false for a label this
// build does not know. It is the one place a trust-policy label becomes a scheme of common.json.
func SchemeOfAlgorithm(label string) (Scheme, bool) {
	switch label {
	case "ecdsa-p256-sha256":
		return SchemeECDSAP256SHA256, true
	case "rsa-2048-pss-sha256":
		return SchemeRSAPSSSHA256, true
	case "rsa-2048-pkcs1-sha256":
		return SchemeRSAPKCS1v15SHA256, true
	case cryptojob.AlgMLDSA65:
		return SchemeMLDSA65, true
	default:
		return "", false
	}
}

// Fits reports whether a public key fits a declared scheme: P-256 ECDSA for ecdsa-p256-sha256, RSA of at least 2048
// bits for rsa-pkcs1v15-sha256 and rsa-pss-sha256, and a lock key (cryptojob.PublicKey) whose algorithm is the scheme
// and whose key parses, for ecdsa-p256-sha256 and ml-dsa-65. Every other key or scheme does not fit.
func Fits(public crypto.PublicKey, scheme Scheme) bool {
	if lock, ok := public.(cryptojob.PublicKey); ok {
		return fitsLock(lock, scheme)
	}
	switch scheme {
	case SchemeECDSAP256SHA256:
		key, ok := public.(*ecdsa.PublicKey)
		return ok && key.Curve == elliptic.P256()
	case SchemeRSAPKCS1v15SHA256, SchemeRSAPSSSHA256:
		key, ok := public.(*rsa.PublicKey)
		return ok && key.N != nil && key.N.BitLen() >= minRSABits
	case SchemeMLDSA65: // only a lock key carries ml-dsa-65
		return false
	default:
		return false
	}
}

// fitsLock reports whether a lock key is a parsable key of the scheme's algorithm, through the one key parser of
// cryptojob.
func fitsLock(lock cryptojob.PublicKey, scheme Scheme) bool {
	if scheme != SchemeECDSAP256SHA256 && scheme != SchemeMLDSA65 || lock.Algorithm != string(scheme) {
		return false
	}
	parsed, err := cryptojob.ParsePublic(lock.Algorithm, lock.Bytes, lock.Generation)
	return err == nil && parsed.ID == lock.ID
}

// lookup returns the trusted key with the keyid.
func (s *KeySet) lookup(id string) (Key, bool) {
	if s == nil {
		return Key{}, false
	}
	key, ok := s.keys[id]
	return key, ok
}
