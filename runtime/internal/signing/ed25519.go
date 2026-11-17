package signing

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"strings"
)

// Ed25519SignatureHeader is the header HighLevel sends the base64 Ed25519 signature of a delivery's raw body in. The
// legacy RSA header X-WH-Signature is never read.
const Ed25519SignatureHeader = "X-GHL-Signature"

// verifyEd25519 checks X-GHL-Signature as the Ed25519 signature of the raw body under the public key the Secret holds,
// PEM or the base64 of its DER form. The vendor signs no timestamp, so no clock is read and a repeat is refused by its
// delivery id alone.
func verifyEd25519(r Request) error {
	key, ok := PublicKey(r.Secret)
	text := strings.TrimSpace(r.Header.Get(Ed25519SignatureHeader))
	signature, err := base64.StdEncoding.DecodeString(text)
	if !ok || err != nil || len(signature) != ed25519.SignatureSize || !ed25519.Verify(key, r.Body, signature) {
		return ErrRefused
	}
	return nil
}

// PublicKey reads an Ed25519 public key written as PEM or as the base64 of its DER form, and no other kind of key.
func PublicKey(text string) (ed25519.PublicKey, bool) {
	text = strings.TrimSpace(text)
	der, err := base64.StdEncoding.DecodeString(text)
	if block, _ := pem.Decode([]byte(text)); block != nil {
		der, err = block.Bytes, nil
	}
	if err != nil {
		return nil, false
	}
	parsed, err := x509.ParsePKIXPublicKey(der)
	key, ok := parsed.(ed25519.PublicKey)
	return key, err == nil && ok
}
