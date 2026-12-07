package egret

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/egret/serverid"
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

// The named refusals: a reply on another contract version, a document whose freshness or shape does not read, one
// outside its window, one whose nonce was seen before, one whose sequence is not above the last accepted, an enrolment
// code that expired, was used, or was tried too often, fingerprints that do not match the two a person confirmed, and a
// saved trusted root that no longer reads.
// A signature failure is a Refusal carrying the dsse code itself, such as wrong-key or jws-refused.
var (
	ErrContractVersion     = Refusal{Code: "contract-version"}
	ErrShape               = Refusal{Code: "document-shape"}
	ErrWindow              = Refusal{Code: "document-window"}
	ErrOlder               = Refusal{Code: "document-older"}
	ErrReplay              = Refusal{Code: "document-replay"}
	ErrCodeExpired         = Refusal{Code: "enrol-code-expired"}
	ErrCodeUsed            = Refusal{Code: "enrol-code-used"}
	ErrCodeRateLimited     = Refusal{Code: "enrol-rate-limited"}
	ErrFingerprintMismatch = Refusal{Code: "fingerprint-mismatch"}
	ErrRootUnreadable      = Refusal{Code: "trusted-root-unreadable"}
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

// ServerID is the id of this server a desired state names and every road reply carries in its baori-server header: the
// server fingerprint with no spaces, 64 lowercase hex characters. A state with no readable server key has none yet.
func ServerID(state State) string {
	key, err := ParseKey(state.ServerKey)
	if err != nil {
		return ""
	}
	fingerprint, err := Fingerprint(key.Public())
	if err != nil {
		return ""
	}
	return strings.ReplaceAll(fingerprint, " ", "")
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

// EnrolRequest is what the connector sends to Egret: the enrolment code, the server public key as PKIX DER base64, the
// environment the code was issued for, which Egret's attempt limit counts by, and, when the install command carries
// an enrolment proof secret, the proof that ties this server key to that install command. When the server has a public
// origin it also carries that origin and the server's name, the same pair observed state reports, so Egret shows the
// server by the name its viewing links and statements are checked against. It is the enrol-request.json shape.
type EnrolRequest struct {
	Code         string `json:"code"`
	PublicKey    string `json:"public_key"`
	Environment  string `json:"environment,omitempty"`
	Proof        string `json:"proof,omitempty"`
	ServerOrigin string `json:"server_origin,omitempty"`
	ServerName   string `json:"server_name,omitempty"`
}

// enrolCodePattern is the enrolment code enrol-request.json takes, and base64Pattern the standard base64 its public
// key and proof travel in.
var (
	enrolCodePattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)
	base64Pattern    = regexp.MustCompile(`^[A-Za-z0-9+/]*={0,2}$`)
)

// The lengths enrol-request.json allows for the public key and the proof.
const (
	minEnrolBase64 = 4
	maxEnrolKey    = 4096
	maxEnrolProof  = 256
)

// Valid refuses an enrol request out of its contract shape: a code or public key that is missing or not its shape, an
// environment that is not a name, a proof that is not base64, an origin with a path, query, userinfo, trailing slash or
// a scheme other than https (http for localhost alone), or a name without its origin. A hostile origin is never sent.
func (r EnrolRequest) Valid() error {
	if !enrolCodePattern.MatchString(r.Code) || !validBase64(r.PublicKey, maxEnrolKey) {
		return ErrShape
	}
	if r.Proof != "" && !validBase64(r.Proof, maxEnrolProof) {
		return ErrShape
	}
	if r.Environment != "" && !environmentPattern.MatchString(r.Environment) {
		return ErrShape
	}
	if !ValidServerIdentity(r.ServerOrigin, r.ServerName) {
		return ErrShape
	}
	return nil
}

func validBase64(value string, longest int) bool {
	return len(value) >= minEnrolBase64 && len(value) <= longest && base64Pattern.MatchString(value)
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

// EnrolProof is the enrolment proof: HMAC-SHA256 under the enrolment proof secret the install command carries, over
// the server public key as PKIX DER, as standard base64. Egret's client made the secret outside the AI and Eliyce never
// saw it, so Egret checks by machine that the key enrolling is the one this install command made.
func EnrolProof(secret []byte, public crypto.PublicKey) (string, error) {
	der, err := x509.MarshalPKIXPublicKey(public)
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write(der)
	return base64.StdEncoding.EncodeToString(mac.Sum(nil)), nil
}

// ProvedRequest is the enrol request carrying the enrolment proof under the install command's secret.
func (e *Enrolment) ProvedRequest(secret []byte) (EnrolRequest, error) {
	request, err := e.Request()
	if err != nil {
		return EnrolRequest{}, err
	}
	if request.Proof, err = EnrolProof(secret, e.key.Public()); err != nil {
		return EnrolRequest{}, err
	}
	return request, nil
}

// CheckDocument confirms trust by machine: the document key fingerprint the install command carries must equal the
// fingerprint of the document key the connector pinned, in any case, spacing or with a sha256: prefix. Nothing waits
// for a person to compare fingerprints; they are printed for display only. A mismatch, or no expected fingerprint, is
// fingerprint-mismatch and the connector stays pending.
func (e *Enrolment) CheckDocument(expected string) (State, error) {
	want, got := []byte(plainFingerprint(expected)), []byte(plainFingerprint(e.documentFP))
	if expected == "" || subtle.ConstantTimeCompare(want, got) != 1 {
		return State{}, ErrFingerprintMismatch
	}
	return State{Trust: Confirmed, ServerFingerprint: e.serverFP, DocumentFingerprint: e.documentFP}, nil
}

func plainFingerprint(fingerprint string) string {
	plain := strings.ToLower(strings.ReplaceAll(fingerprint, " ", ""))
	return strings.TrimPrefix(plain, "sha256:")
}

// machineTrust grants trust when the install command carries an enrolment proof secret: the document key is checked
// by machine and the server key is proved to Egret by the enrolment proof, so no fingerprint is confirmed by eye.
func machineTrust(prior State, enrol *Enrolment, expectDocument string) (State, error) {
	confirmed, err := enrol.CheckDocument(expectDocument)
	if err != nil {
		return prior, err
	}
	prior.Trust = confirmed.Trust
	prior.ServerFingerprint = confirmed.ServerFingerprint
	prior.DocumentFingerprint = confirmed.DocumentFingerprint
	return prior, nil
}

// requestOf is the enrol request the connector sends: with the enrolment proof when the install command carries its
// secret.
func requestOf(enrol *Enrolment, proofKey []byte) (EnrolRequest, error) {
	if len(proofKey) == 0 {
		return enrol.Request()
	}
	return enrol.ProvedRequest(proofKey)
}

// installFirst stores the first trust policy the install command carries before the enrol request leaves, so a first
// policy the chain verifier refuses stops enrolment. A connector already enrolled installs nothing.
func installFirst(ctx context.Context, state State, cfg serveConfig) error {
	if state.Enrolled || cfg.parts.FirstPolicy == nil {
		return nil
	}
	return cfg.parts.FirstPolicy(ctx)
}

// enrolOnce sends the production enrol request the first time, with the code from the secret store, the server public
// key and, when the install command carries its secret, the enrolment proof, and records that Egret accepted it under
// a new enrolment id, so a restart never spends the single-use code again. Enrolling again starts a new enrolment id
// and deletes the old enrolment's sequence counters.
func enrolOnce(ctx context.Context, state State, enrol *Enrolment, cfg serveConfig) (State, error) {
	if state.Enrolled || cfg.parts.Enrol == nil {
		return state, nil
	}
	request, err := requestOf(enrol, cfg.proofKey)
	if err != nil {
		return state, err
	}
	request = cfg.withIdentity(request)
	if err := cfg.parts.Enrol(ctx, cfg.http, request); err != nil {
		return state, err
	}
	state = state.ReEnrolled(NewEnrolmentID())
	state.Enrolled = true
	return state, nil
}

// withIdentity adds the server's origin and name to the enrol request. A server with no usable origin still enrols,
// without them, and says how to set one.
func (c serveConfig) withIdentity(request EnrolRequest) EnrolRequest {
	if c.env == nil {
		return request
	}
	identity := serverid.Of(c.env)
	request.ServerOrigin, request.ServerName = identity.Origin, identity.Name
	if note := serverid.Missing(c.env); note != "" {
		out := c.notes
		if out == nil {
			out = os.Stderr
		}
		_, _ = fmt.Fprintln(out, note)
	}
	return request
}
