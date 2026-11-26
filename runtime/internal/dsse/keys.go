package dsse

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
)

// minRSABits is the smallest RSA modulus a key set trusts.
const minRSABits = 2048

// NewKeySet builds the set of trusted keys. A key that is not a P-256 ECDSA key or an RSA key of at least 2048 bits,
// a key whose type does not fit its declared scheme, an unknown scheme or a keyid named twice refuses the whole set
// with unsupported-key.
func NewKeySet(keys ...Key) (*KeySet, error) {
	set := &KeySet{keys: make(map[string]Key, len(keys))}
	for _, key := range keys {
		if _, dup := set.keys[key.ID]; dup || !Fits(key.Public, key.Scheme) {
			return nil, Refuse(CodeUnsupportedKey)
		}
		set.keys[key.ID] = key
	}
	return set, nil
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
	default:
		return "", false
	}
}

// Fits reports whether a public key fits a declared scheme: P-256 ECDSA for ecdsa-p256-sha256, RSA of at least 2048
// bits for rsa-pkcs1v15-sha256 and rsa-pss-sha256. Every other key or scheme does not fit.
func Fits(public crypto.PublicKey, scheme Scheme) bool {
	switch scheme {
	case SchemeECDSAP256SHA256:
		key, ok := public.(*ecdsa.PublicKey)
		return ok && key.Curve == elliptic.P256()
	case SchemeRSAPKCS1v15SHA256, SchemeRSAPSSSHA256:
		key, ok := public.(*rsa.PublicKey)
		return ok && key.N != nil && key.N.BitLen() >= minRSABits
	default:
		return false
	}
}

// lookup returns the trusted key with the keyid.
func (s *KeySet) lookup(id string) (Key, bool) {
	if s == nil {
		return Key{}, false
	}
	key, ok := s.keys[id]
	return key, ok
}
