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

// Refusal is a refusal with a named reason code. It is ErrRefused under errors.Is, and its text is the code alone, so a
// person reads why without any value the refusal was about.
type Refusal struct {
	Code string
}

// Error gives the reason code.
func (r Refusal) Error() string {
	return r.Code
}

// Unwrap makes every named refusal an ErrRefused.
func (r Refusal) Unwrap() error {
	return ErrRefused
}

// The named refusals: a reply on another contract version, a document whose signature no pinned key made, one whose
// claims do not read, one outside its time window, one equal to or older than the last applied, an enrolment code that
// expired, was used, or was tried too often, and fingerprints that do not match the two a person confirmed.
var (
	ErrContractVersion     = Refusal{Code: "contract-version"}
	ErrSignature           = Refusal{Code: "document-signature"}
	ErrShape               = Refusal{Code: "document-shape"}
	ErrWindow              = Refusal{Code: "document-window"}
	ErrOlder               = Refusal{Code: "document-older"}
	ErrReplay              = Refusal{Code: "document-replay"}
	ErrCodeExpired         = Refusal{Code: "enrol-code-expired"}
	ErrCodeUsed            = Refusal{Code: "enrol-code-used"}
	ErrCodeRateLimited     = Refusal{Code: "enrol-rate-limited"}
	ErrFingerprintMismatch = Refusal{Code: "fingerprint-mismatch"}
)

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

// EnrolRequest is what the connector sends to Egret: the enrolment code, the server public key as PKIX DER base64, and
// the environment the code was issued for, which Egret's attempt limit counts by.
type EnrolRequest struct {
	Code        string `json:"code"`
	PublicKey   string `json:"public_key"`
	Environment string `json:"environment,omitempty"`
}

// NewEnrolment makes an ECDSA P-256 key pair on the server and computes the two fingerprints: the server key and
// Egret's pinned document key.
func NewEnrolment(code string, documentKey crypto.PublicKey) (*Enrolment, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	return NewEnrolmentWithKey(key, code, documentKey)
}

// NewEnrolmentWithKey makes an enrolment over a server key that already exists, so a restart reuses the same key and
// shows the same server fingerprint a person confirmed.
func NewEnrolmentWithKey(key *ecdsa.PrivateKey, code string, documentKey crypto.PublicKey) (*Enrolment, error) {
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

// MarshalKey encodes a server key as PKCS8 DER base64, so it persists on durable storage across a restart.
func MarshalKey(key *ecdsa.PrivateKey) (string, error) {
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(der), nil
}

// ParseKey reads a server key back from its PKCS8 DER base64.
func ParseKey(encoded string) (*ecdsa.PrivateKey, error) {
	der, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, err
	}
	parsed, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		return nil, err
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok {
		return nil, ErrRefused
	}
	return key, nil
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
	if !e.Matches(server, document) {
		return State{}, ErrRefused
	}
	return State{Trust: Confirmed, ServerFingerprint: e.serverFP, DocumentFingerprint: e.documentFP}, nil
}

// Matches says whether two fingerprints supplied out of band match the two the connector computed. The connector never
// confirms the values it computed itself: a person supplies the expected values and only a match grants trust.
func (e *Enrolment) Matches(server, document string) bool {
	return server == e.serverFP && document == e.documentFP
}
