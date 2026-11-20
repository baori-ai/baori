package egret

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
)

// ErrRefused marks anything the connector will not accept: a bad fingerprint, a wrong signature, an older document, an
// action off the list, a replay, an over-size body or an untrusted connector. It never says which part failed.
var ErrRefused = errors.New("the connector refused this")

// Fingerprint is the SHA-256 of a public key's PKIX DER, as grouped lowercase hex for a person to read and confirm.
func Fingerprint(public crypto.PublicKey) (string, error) {
	der, err := x509.MarshalPKIXPublicKey(public)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(der)
	return group(hex.EncodeToString(sum[:])), nil
}

func publicFromDER(encoded string) (crypto.PublicKey, error) {
	der, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, err
	}
	return ParsePublicKey(der)
}

// ParsePublicKey reads a public key from its PKIX DER, so a command can pin Egret's document key from its environment.
func ParsePublicKey(der []byte) (crypto.PublicKey, error) {
	return x509.ParsePKIXPublicKey(der)
}

func group(raw string) string {
	var parts []string
	for len(raw) > 0 {
		cut := min(4, len(raw))
		parts = append(parts, raw[:cut])
		raw = raw[cut:]
	}
	return strings.Join(parts, " ")
}

// Enrolment is a fresh connector before trust: the server key pair it made, the enrolment code from the install
// command, and the two fingerprints a person confirms. It applies no document until Confirm succeeds.
type Enrolment struct {
	key        *ecdsa.PrivateKey
	code       string
	serverFP   string
	documentFP string
}

// EnrolRequest is what the connector sends to Egret: the enrolment code and the server public key as PKIX DER base64.
type EnrolRequest struct {
	Code      string `json:"code"`
	PublicKey string `json:"public_key"`
}

// NewEnrolment makes an ECDSA P-256 key pair on the server and computes the two fingerprints: the server key and
// Egret's pinned document key.
func NewEnrolment(code string, documentKey crypto.PublicKey) (*Enrolment, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	serverFP, err := Fingerprint(key.Public())
	if err != nil {
		return nil, err
	}
	documentFP, err := Fingerprint(documentKey)
	if err != nil {
		return nil, err
	}
	return &Enrolment{key: key, code: code, serverFP: serverFP, documentFP: documentFP}, nil
}

// Key is the server signing key the connector signs every outbound request with.
func (e *Enrolment) Key() *ecdsa.PrivateKey {
	return e.key
}

// Fingerprints are the two a person confirms: the server key and Egret's pinned document key.
func (e *Enrolment) Fingerprints() (server, document string) {
	return e.serverFP, e.documentFP
}

// Request builds the enrol request carrying the public key and the enrolment code.
func (e *Enrolment) Request() (EnrolRequest, error) {
	der, err := x509.MarshalPKIXPublicKey(e.key.Public())
	if err != nil {
		return EnrolRequest{}, err
	}
	return EnrolRequest{Code: e.code, PublicKey: base64.StdEncoding.EncodeToString(der)}, nil
}

// Confirm gates trust on a person confirming both fingerprints. When both match, it returns a confirmed state holding
// the two fingerprints. Either one wrong, and it refuses and the connector stays pending.
func (e *Enrolment) Confirm(server, document string) (State, error) {
	if server != e.serverFP || document != e.documentFP {
		return State{}, ErrRefused
	}
	return State{Trust: Confirmed, ServerFingerprint: e.serverFP, DocumentFingerprint: e.documentFP}, nil
}
