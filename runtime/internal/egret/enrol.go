package egret

import (
	"context"
	"crypto"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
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

// Fingerprint is the SHA-256 (the digest job) of a public key's PKIX DER, as grouped lowercase hex for a person to
// read and confirm. A key record of the jobs (the server key's Public) is read from its SPKI bytes.
func Fingerprint(public crypto.PublicKey) (string, error) {
	if record, ok := public.(cryptojob.PublicKey); ok {
		return fingerprintOf(record.Bytes)
	}
	der, err := x509.MarshalPKIXPublicKey(public)
	if err != nil {
		return "", err
	}
	return fingerprintOf(der)
}

func fingerprintOf(der []byte) (string, error) {
	sum, err := digest(der)
	if err != nil {
		return "", err
	}
	return group(hex.EncodeToString(sum)), nil
}

// ServerID is the id of this server a desired state names and every road reply carries in its baori-server header: the
// server fingerprint with no spaces, 64 lowercase hex characters. A state with no readable server key has none yet.
func ServerID(state State) string {
	key, err := ParseKey(state.ServerKey)
	if err != nil {
		return ""
	}
	fingerprint, err := fingerprintOf(key.Public().Bytes)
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
	key        cryptojob.PrivateKey
	code       string
	serverFP   string
	documentFP string
}

// EnrolRequest is what the connector sends to Egret: the enrolment code, the server public key as PKIX DER base64, the
// crypto suite version the server speaks (FR-52; covered by the enrolment proof, and a missing one is below Egret's
// floor), the environment the code was issued for, which Egret's attempt limit counts by, and, when the install
// command carries an enrolment proof secret, the proof that ties this server key to that install command. When the
// server has a public origin it also carries that origin and the server's name, the same pair observed state reports,
// so Egret shows the server by the name its viewing links and statements are checked against. It is the
// enrol-request.json shape.
type EnrolRequest struct {
	Code         string `json:"code"`
	PublicKey    string `json:"public_key"`
	Suite        string `json:"suite"`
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

// Valid refuses an enrol request out of its contract shape: a code or public key that is missing or not its shape, a
// suite version that is missing or not YYYY.MM, an environment that is not a name, a proof that is not base64, an
// origin with a path, query, userinfo, trailing slash or a scheme other than https (http for localhost alone), or a
// name without its origin. A hostile origin is never sent.
func (r EnrolRequest) Valid() error {
	if !enrolCodePattern.MatchString(r.Code) || !validBase64(r.PublicKey, maxEnrolKey) {
		return ErrShape
	}
	if _, err := suite.ParseVersion(r.Suite); err != nil {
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

// NewEnrolment makes an ECDSA P-256 key pair on the server through the signing.request job and computes the two
// fingerprints: the server key and Egret's pinned document key.
func NewEnrolment(code string, documentKey crypto.PublicKey) (*Enrolment, error) {
	key, _, err := NewServerKey()
	if err != nil {
		return nil, err
	}
	return NewEnrolmentWithKey(key, code, documentKey)
}

// NewServerKey makes a server key through the signing.request job: one ECDSA P-256 key (D170), with its PKCS8 DER
// base64 encoding that ParseKey reads back.
func NewServerKey() (cryptojob.PrivateKey, string, error) {
	key, private, err := newSigningKey(suite.JobSignRequest, cryptojob.AlgECDSAP256, "", nil)
	if err != nil {
		return nil, "", err
	}
	return key, base64.StdEncoding.EncodeToString(private), nil
}

// NewEnrolmentWithKey makes an enrolment over a server key that already exists, so a restart reuses the same key and
// shows the same server fingerprint a person confirmed.
func NewEnrolmentWithKey(key cryptojob.PrivateKey, code string, documentKey crypto.PublicKey) (*Enrolment, error) {
	if key == nil {
		return nil, ErrRefused
	}
	serverFP, err := fingerprintOf(key.Public().Bytes)
	if err != nil {
		return nil, err
	}
	documentFP, err := Fingerprint(documentKey)
	if err != nil {
		return nil, err
	}
	return &Enrolment{key: key, code: code, serverFP: serverFP, documentFP: documentFP}, nil
}

// MarshalKey encodes a Go private key as PKCS8 DER base64, the form ParseKey reads, so it persists on durable storage
// across a restart. A key made by NewServerKey already comes with this encoding.
func MarshalKey(key crypto.PrivateKey) (string, error) {
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(der), nil
}

// ParseKey reads a server key back from its PKCS8 DER base64 as an ECDSA P-256 signing key of the jobs. Any other key
// is refused.
func ParseKey(encoded string) (cryptojob.PrivateKey, error) {
	der, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, err
	}
	key, err := cryptojob.ParsePrivate(cryptojob.AlgECDSAP256, der, "")
	if err != nil {
		return nil, ErrRefused
	}
	return key, nil
}

// Key is the server signing key the connector signs every outbound request with.
func (e *Enrolment) Key() cryptojob.PrivateKey {
	return e.key
}

// Fingerprints are the two a person confirms: the server key and Egret's pinned document key.
func (e *Enrolment) Fingerprints() (server, document string) {
	return e.serverFP, e.documentFP
}

// Request builds the enrol request carrying the public key, the enrolment code and the suite version this server
// speaks.
func (e *Enrolment) Request() (EnrolRequest, error) {
	return e.request(), nil
}

func (e *Enrolment) request() EnrolRequest {
	return EnrolRequest{
		Code: e.code, PublicKey: base64.StdEncoding.EncodeToString(e.key.Public().Bytes), Suite: Suite(),
	}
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

// EnrolProof is the enrolment proof: the mac job (HMAC-SHA256) under the enrolment proof secret the install command
// carries, over the server public key as PKIX DER, a newline and the suite version as the last line (FR-52), as
// standard base64. Egret's client made the secret outside the AI and Eliyce never saw it, so Egret checks by machine
// that the key enrolling is the one this install command made, and the suite cannot be changed in transit.
func EnrolProof(secret, publicDER []byte, suiteVersion string) (string, error) {
	sum, err := macOf(cryptojob.RawSecret(secret), enrolProofInput(publicDER, suiteVersion))
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(sum), nil
}

func enrolProofInput(publicDER []byte, suiteVersion string) []byte {
	input := append([]byte(nil), publicDER...)
	input = append(input, '\n')
	return append(input, suiteVersion...)
}

// VerifyEnrolProof is the Egret side of the enrolment proof: it agrees the request's suite against this server's own
// floor first (a missing one is below the floor, cryptojob.ErrBelowFloor), then recomputes the proof from the
// request's public key and suite under secret and compares in constant time. It gives the agreed version. Every
// refusal is ErrRefused under errors.Is.
func VerifyEnrolProof(secret []byte, request EnrolRequest) (suite.Version, error) {
	agreed, err := request.Agree()
	if err != nil {
		return suite.Version{}, err
	}
	der, err := base64.StdEncoding.DecodeString(request.PublicKey)
	if err != nil {
		return suite.Version{}, refused(nil)
	}
	want, err := EnrolProof(secret, der, request.Suite)
	if err != nil {
		return suite.Version{}, refused(err)
	}
	if subtle.ConstantTimeCompare([]byte(want), []byte(request.Proof)) != 1 {
		return suite.Version{}, refused(nil)
	}
	return agreed, nil
}

// Agree is version agreement on an enrol request (FR-24): its suite must be at or above this server's own floor, and
// a missing one is below it (cryptojob.ErrBelowFloor). It gives the older of this server's suite and the request's.
// An Egret with no proof secret, such as the stand-in, still runs it.
func (r EnrolRequest) Agree() (suite.Version, error) {
	return agreeFor(suite.JobMAC, r.Suite)
}

// ProvedRequest is the enrol request carrying the enrolment proof under the install command's secret.
func (e *Enrolment) ProvedRequest(secret []byte) (EnrolRequest, error) {
	request := e.request()
	var err error
	if request.Proof, err = EnrolProof(secret, e.key.Public().Bytes, request.Suite); err != nil {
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
