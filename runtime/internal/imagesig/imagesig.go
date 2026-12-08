// Package imagesig is the one check of an image signature: a cosign simple-signing payload naming the image digest,
// signed with ECDSA P-256 over SHA-256 by the customer's key. It is the one format baori build and baori ship sign and
// the document cosign stores beside an image in a registry, so one check serves them all. The signature is read in
// one place, here: a cosign sign-blob bundle (cosign 3's default, in the newer messageSignature or the older
// base64Signature form) or, for images signed before the bundle became the one format, a plain base64 signature. The
// payload and signature travel with the image, so nothing here reaches a registry. The connector and every driver call
// this verifier.
//
// An image Baori itself makes (the runtime and connector images of the release root) also carries Baori's own two
// long-lived locks (C3, FR-15): an ECDSA P-256 and an ML-DSA-65 signature over the DSSE PAE of the same payload, each
// naming its key id. SignLocks makes them and CheckLocks checks them by the two-lock rule of cryptojob/twolock; the
// cosign signature beside them stays as the registry protocol needs.
package imagesig

import (
	"crypto/sha256"
	"encoding/asn1"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/twolock"
	"github.com/baori-ai/baori/runtime/internal/dsse"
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
	// ErrSignatureUnreadable refuses a signature that is neither a cosign bundle holding a signature nor an ECDSA
	// signature, raw or base64; a bundle that parses is never read again as base64.
	ErrSignatureUnreadable = errors.New("imagesig: the signature is not a cosign bundle or an ECDSA signature")
	// ErrRepositoryMismatch refuses a payload whose docker-reference names another repository than the image's.
	ErrRepositoryMismatch = errors.New("imagesig: the signed payload names another repository")
)

type simpleSigning struct {
	Critical struct {
		Identity struct {
			Reference string `json:"docker-reference"`
		} `json:"identity"`
		Image struct {
			Digest string `json:"docker-manifest-digest"`
		} `json:"image"`
		Type string `json:"type"`
	} `json:"critical"`
}

// ParseKey reads the cosign PEM public key, an ECDSA P-256 key in PKIX form, through the one key parser and scheme
// rule of internal/dsse: the key enters a dsse key set under ecdsa-p256-sha256, so a key that set refuses is refused
// here too. Empty input is ErrNoKey.
func ParseKey(pemBytes []byte) (cryptojob.PublicKey, error) {
	if len(strings.TrimSpace(string(pemBytes))) == 0 {
		return cryptojob.PublicKey{}, ErrNoKey
	}
	entry, err := dsse.KeyFromPEM(imageKeyID, dsse.SchemeECDSAP256SHA256, pemBytes)
	if err == nil {
		_, err = dsse.NewKeySet(entry)
	}
	if err != nil {
		return cryptojob.PublicKey{}, errNotP256
	}
	k, err := cryptojob.ParsePublicPEM(pemBytes, "")
	if err != nil {
		return cryptojob.PublicKey{}, errNotP256
	}
	return k, nil
}

// imageKeyID names the customer's image key inside its dsse key set.
const imageKeyID = "image"

// errNotP256 refuses a trusted key that is not one ECDSA P-256 public key in PEM form.
var errNotP256 = errors.New("imagesig: the trusted key is not an ECDSA P-256 PEM public key; give the cosign.pub " +
	"the image was signed with")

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
// repository@sha256:<64 hex>, the payload and signature must verify against key for that digest, and a payload that
// names a docker-reference must name the image's repository, any tag aside.
func CheckImage(key cryptojob.PublicKey, repository, digest string, payload, signature []byte) error {
	if key.ID == "" {
		return ErrNoKey
	}
	ref := repository
	if digest != "" {
		ref += "@" + digest
	}
	name, _, err := ParseRef(ref)
	if err != nil {
		return err
	}
	document, err := verified(key, digest, payload, signature)
	if err != nil {
		return err
	}
	if signed := document.Critical.Identity.Reference; signed != "" && repositoryOf(signed) != name {
		return fmt.Errorf("%w: signed for %s, deploying %s", ErrRepositoryMismatch, signed, name)
	}
	return nil
}

// repositoryOf is a docker-reference without its tag or digest.
func repositoryOf(reference string) string {
	name, _, _ := strings.Cut(reference, "@")
	if slash := strings.LastIndex(name, "/"); strings.LastIndex(name, ":") > slash {
		name = name[:strings.LastIndex(name, ":")]
	}
	return name
}

// Verify checks that payload is a cosign simple-signing document naming digest and that signature, a cosign bundle or
// raw or base64 ASN.1 DER, is ECDSA P-256 over SHA-256 of payload by key.
func Verify(key cryptojob.PublicKey, digest string, payload, signature []byte) error {
	_, err := verified(key, digest, payload, signature)
	return err
}

func verified(key cryptojob.PublicKey, digest string, payload, signature []byte) (simpleSigning, error) {
	if key.ID == "" {
		return simpleSigning{}, ErrNoKey
	}
	if len(signature) == 0 {
		return simpleSigning{}, ErrUnsigned
	}
	document, err := documentOf(digest, payload)
	if err != nil {
		return document, err
	}
	return document, signedBy(key, payload, signature)
}

// documentOf reads payload as a cosign simple-signing document naming digest.
func documentOf(digest string, payload []byte) (simpleSigning, error) {
	var document simpleSigning
	if len(payload) == 0 {
		return document, ErrUnsigned
	}
	if err := json.Unmarshal(payload, &document); err != nil {
		return document, fmt.Errorf("%w: %w", ErrTampered, err)
	}
	signed := document.Critical.Image.Digest
	if document.Critical.Type != SimpleSigningType || !validDigest(signed) {
		return document, ErrTampered
	}
	if !validDigest(digest) || signed != digest {
		return document, fmt.Errorf("%w: signed %s, deploying %q", ErrDigestMismatch, signed, digest)
	}
	return document, nil
}

// LockPayloadType is the DSSE payload type Baori's two locks on an image payload sign under: the release type, since
// only Baori's own release images carry them.
const LockPayloadType = "application/vnd.baori.release.v1+json"

// SignLocks signs an image's simple-signing payload with both long-lived locks of Baori's key generation g, over the
// DSSE PAE of LockPayloadType and the payload. Each signature names its key id.
func SignLocks(g twolock.Generation, payload []byte) ([]twolock.WireSignature, error) {
	sigs, err := twolock.Sign(g, twolock.PAE(LockPayloadType, payload))
	if err != nil {
		return nil, err
	}
	return twolock.ToWire(sigs), nil
}

// CheckLocks is the check of an image Baori made: the image must be named repository@sha256:<64 hex>, the payload
// must be a simple-signing document naming that digest and, when it names one, that repository, and locks must pass
// the two-lock rule under keys at now: every lock the suite requires, valid, from one generation. It gives the
// generation that passed. One lock alone, a cosign signature alone or a Sigstore signature alone never passes.
func CheckLocks(keys twolock.KeySet, repository, digest string, payload []byte, locks []twolock.WireSignature,
	now time.Time,
) (string, error) {
	if keys == nil {
		return "", ErrNoKey
	}
	name, _, err := ParseRef(repository + "@" + digest)
	if err != nil {
		return "", err
	}
	document, err := documentOf(digest, payload)
	if err != nil {
		return "", err
	}
	if signed := document.Critical.Identity.Reference; signed != "" && repositoryOf(signed) != name {
		return "", fmt.Errorf("%w: signed for %s, deploying %s", ErrRepositoryMismatch, signed, name)
	}
	if len(locks) == 0 {
		return "", ErrUnsigned
	}
	sigs, err := twolock.FromWire(locks)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrSignatureUnreadable, err)
	}
	generation, err := twolock.Verify(keys, twolock.PAE(LockPayloadType, payload), sigs, now)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrWrongKey, err)
	}
	return generation, nil
}

// signedBy checks that the signature over the payload was made by key: ErrSignatureUnreadable when it cannot be read,
// ErrWrongKey only when it reads and another key made it.
func signedBy(key cryptojob.PublicKey, payload, signature []byte) error {
	der, err := derOf(signature)
	if err != nil {
		return err
	}
	if cryptojob.Verify(suite.JobSignRequest, key, payload, cryptojob.Signature{KeyID: key.ID, Value: der}) != nil {
		return ErrWrongKey
	}
	return nil
}

// bundle is the part of a cosign sign-blob bundle the check reads: the signature alone. The key or certificate a
// bundle carries in its verificationMaterial is never read, so only the pinned key can make a signature pass.
type bundle struct {
	Base64Signature  *string `json:"base64Signature"`
	MessageSignature *struct {
		Signature string `json:"signature"`
	} `json:"messageSignature"`
}

// bundled gives the signature a cosign bundle holds, in the newer messageSignature or the older base64Signature form.
func bundled(raw []byte) ([]byte, error) {
	var b bundle
	inner := ""
	if json.Unmarshal(raw, &b) == nil {
		switch {
		case b.MessageSignature != nil:
			inner = b.MessageSignature.Signature
		case b.Base64Signature != nil:
			inner = *b.Base64Signature
		}
	}
	decoded, err := base64.StdEncoding.DecodeString(inner)
	if inner == "" || err != nil {
		return nil, fmt.Errorf("%w: the bundle holds no base64 signature", ErrSignatureUnreadable)
	}
	return decoded, nil
}

// derOf gives the ASN.1 DER signature: from a cosign bundle when the signature is JSON, from base64 or as it is
// otherwise. A JSON value that is not a bundle holding a base64 signature, or bytes that are not an ECDSA signature,
// are ErrSignatureUnreadable.
func derOf(signature []byte) ([]byte, error) {
	trimmed := strings.TrimSpace(string(signature))
	der := signature
	if json.Valid([]byte(trimmed)) {
		inner, err := bundled([]byte(trimmed))
		if err != nil {
			return nil, err
		}
		der = inner
	} else if decoded, err := base64.StdEncoding.DecodeString(trimmed); err == nil {
		der = decoded
	}
	var parts struct{ R, S *big.Int }
	if rest, err := asn1.Unmarshal(der, &parts); err != nil || len(rest) > 0 {
		return nil, fmt.Errorf("%w: it is not an ASN.1 ECDSA signature", ErrSignatureUnreadable)
	}
	return der, nil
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
