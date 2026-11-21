// Package imagesig is the one check of an image signature: a cosign simple-signing payload naming the image digest,
// signed with ECDSA P-256 over SHA-256 by the customer's key. The payload and signature travel with the image, so
// nothing here reaches a registry. The connector and every driver call this verifier.
package imagesig

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"strings"
)

// SimpleSigningType is the critical.type every cosign simple-signing payload carries.
const SimpleSigningType = "cosign container image signature"

var (
	// ErrUnsigned refuses an image with no signature or no payload.
	ErrUnsigned = errors.New("imagesig: the image is not signed")
	// ErrWrongKey refuses a signature the trusted key did not make.
	ErrWrongKey = errors.New("imagesig: the signature was not made by the trusted key")
	// ErrTampered refuses a payload that is not a cosign simple-signing document.
	ErrTampered = errors.New("imagesig: the signed payload is not a cosign simple-signing document")
	// ErrDigestMismatch refuses a payload that names another image digest.
	ErrDigestMismatch = errors.New("imagesig: the signed payload names another image digest")
	// ErrTagOnly refuses an image reference with no sha256 digest.
	ErrTagOnly = errors.New("imagesig: the image is named by tag only, not by digest")
	// ErrNoKey refuses a check when no trusted key is configured.
	ErrNoKey = errors.New("imagesig: no trusted key is configured")
)

type simpleSigning struct {
	Critical struct {
		Image struct {
			Digest string `json:"docker-manifest-digest"`
		} `json:"image"`
		Type string `json:"type"`
	} `json:"critical"`
}

// ParseKey reads the cosign PEM public key, an ECDSA P-256 key in PKIX form. Empty input is ErrNoKey.
func ParseKey(pemBytes []byte) (*ecdsa.PublicKey, error) {
	if len(strings.TrimSpace(string(pemBytes))) == 0 {
		return nil, ErrNoKey
	}
	block, _ := pem.Decode(pemBytes)
	if block == nil || block.Type != "PUBLIC KEY" {
		return nil, errors.New("imagesig: the trusted key is not a PEM public key")
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("imagesig: the trusted key does not parse: %w", err)
	}
	key, ok := parsed.(*ecdsa.PublicKey)
	if !ok || key.Curve != elliptic.P256() {
		return nil, errors.New("imagesig: the trusted key is not an ECDSA P-256 key")
	}
	return key, nil
}

// ParseRef splits repository@sha256:<64 hex> into the repository, without any tag, and the digest. A reference with
// no digest is ErrTagOnly.
func ParseRef(ref string) (repository, digest string, err error) {
	name, digest, pinned := strings.Cut(strings.TrimSpace(ref), "@")
	if !pinned {
		return "", "", ErrTagOnly
	}
	if !validDigest(digest) {
		return "", "", fmt.Errorf("%w: %q is not sha256:<64 hex>", ErrTagOnly, digest)
	}
	if slash := strings.LastIndex(name, "/"); strings.LastIndex(name, ":") > slash {
		name = name[:strings.LastIndex(name, ":")]
	}
	if name == "" {
		return "", "", errors.New("imagesig: the image reference names no repository")
	}
	return name, digest, nil
}

// CheckImage is the one image check every deploy path runs: a trusted key must be set, the image must be named
// repository@sha256:<64 hex>, and the payload and signature must verify against key for that digest.
func CheckImage(key *ecdsa.PublicKey, repository, digest string, payload, signature []byte) error {
	if key == nil {
		return ErrNoKey
	}
	ref := repository
	if digest != "" {
		ref += "@" + digest
	}
	if _, _, err := ParseRef(ref); err != nil {
		return err
	}
	return Verify(key, digest, payload, signature)
}

// Verify checks that payload is a cosign simple-signing document naming digest and that signature, raw or base64
// ASN.1 DER, is ECDSA P-256 over SHA-256 of payload by key.
func Verify(key *ecdsa.PublicKey, digest string, payload, signature []byte) error {
	if key == nil {
		return ErrNoKey
	}
	if len(payload) == 0 || len(signature) == 0 {
		return ErrUnsigned
	}
	var document simpleSigning
	if err := json.Unmarshal(payload, &document); err != nil {
		return fmt.Errorf("%w: %w", ErrTampered, err)
	}
	signed := document.Critical.Image.Digest
	if document.Critical.Type != SimpleSigningType || !validDigest(signed) {
		return ErrTampered
	}
	if !validDigest(digest) || signed != digest {
		return fmt.Errorf("%w: signed %s, deploying %q", ErrDigestMismatch, signed, digest)
	}
	sum := sha256.Sum256(payload)
	if !ecdsa.VerifyASN1(key, sum[:], derOf(signature)) {
		return ErrWrongKey
	}
	return nil
}

func derOf(signature []byte) []byte {
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(signature)))
	if err != nil {
		return signature
	}
	return decoded
}

func validDigest(digest string) bool {
	hex, ok := strings.CutPrefix(digest, "sha256:")
	if !ok || len(hex) != sha256.Size*2 {
		return false
	}
	for _, r := range hex {
		if !strings.ContainsRune("0123456789abcdef", r) {
			return false
		}
	}
	return true
}
