package egret

import (
	"crypto"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/stricter"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/version"
	"github.com/baori-ai/baori/runtime/internal/dsse"
)

// clockTolerance is how far an outbound request's time may be from the verifier's clock, either way.
const clockTolerance = 60 * time.Second

// The suite loader and the jobs this package calls. They are variables only so a test can make one fail; nothing
// else sets them.
var (
	loadSuite     = suite.Load              //nolint:gochecknoglobals // test seam over the suite loader
	digest        = cryptojob.Digest        //nolint:gochecknoglobals // test seam over the digest job
	signRequest   = cryptojob.SignRequest   //nolint:gochecknoglobals // test seam over the signing.request job
	newSigningKey = cryptojob.NewSigningKey //nolint:gochecknoglobals // test seam over key making
	macOf         = cryptojob.MAC           //nolint:gochecknoglobals // test seam over the mac job
)

// The headers a signed request travels with: HeaderSignature carries the JSON Signature, HeaderSuite the plain suite
// version for a person reading logs. HeaderSuite is never trusted; the suite that counts is the one inside the
// signature.
const (
	HeaderSignature = "Baori-Signature"
	HeaderSuite     = "Baori-Suite"
)

// Signature is the detached signature over a request between two runtimes' calls between agents: the method, the
// path, the body SHA-256, the time, a one-time number, the crypto suite version the sender speaks and the id of the
// key that signed, all signed with one ECDSA P-256 lock through the signing.request job (D170, FR-51). It travels in
// headers beside the request. The connector's sync call to Egret does not use it: that call is a DSSE envelope
// (SignDocument). A request with no suite leaves the field out and is refused as below the floor.
type Signature struct {
	Method   string `json:"method"`
	Path     string `json:"path"`
	BodyHash string `json:"body_hash"`
	Issued   int64  `json:"issued"`
	Nonce    string `json:"nonce"`
	Suite    string `json:"suite,omitempty"`
	KeyID    string `json:"kid"`
	Value    string `json:"value"`
}

// Suite is the crypto suite version this server speaks, from its own crypto-suite.json, as the signed requests and the
// enrol request carry it. It is empty when the suite does not load, so the receiver refuses it as below the floor.
func Suite() string {
	s, err := loadSuite()
	if err != nil {
		return ""
	}
	return s.Version.String()
}

// SignRequest signs the method, path, body hash, time, one-time number, suite version and key id with the server key
// through the signing.request job, and gives the detached signature.
func SignRequest(key cryptojob.PrivateKey, suiteVersion, method, path string, body []byte, issued time.Time,
	nonce string,
) (Signature, error) {
	if key == nil {
		return Signature{}, ErrRefused
	}
	hash, err := bodyHash(body)
	if err != nil {
		return Signature{}, err
	}
	sig := Signature{
		Method: method, Path: path, BodyHash: hash, Issued: issued.Unix(), Nonce: nonce, Suite: suiteVersion,
		KeyID: string(key.ID()),
	}
	signed, err := signRequest(key, []byte(sig.canonical()))
	if err != nil {
		return Signature{}, err
	}
	sig.Value = base64.StdEncoding.EncodeToString(signed.Value)
	return sig, nil
}

// VerifyRequest agrees the suite version first, refusing a missing one or one below this server's floor, then resolves
// the key id to exactly one key (never trying every key), and refuses a request whose body hash does not match, whose
// clock is more than sixty seconds off, whose signature does not verify under that key, or whose one-time number was
// seen before. It gives the agreed version: the older of this server's and the sender's. Every refusal is ErrRefused
// under errors.Is; a suite below the floor is also cryptojob.ErrBelowFloor, an unknown key cryptojob.ErrKeyNotFound
// and a bad signature cryptojob.ErrBadSignature.
func VerifyRequest(keys cryptojob.PublicKeys, sig Signature, body []byte, now time.Time, seen NonceSeen,
) (suite.Version, error) {
	agreed, err := agreeFor(suite.JobSignRequest, sig.Suite)
	if err != nil {
		return suite.Version{}, err
	}
	public, err := keyOf(keys, sig.KeyID)
	if err != nil {
		return suite.Version{}, err
	}
	if !fresh(sig, body, now) {
		return suite.Version{}, refused(nil)
	}
	raw, err := base64.StdEncoding.DecodeString(sig.Value)
	if err != nil {
		return suite.Version{}, refused(nil)
	}
	checked := cryptojob.Signature{KeyID: cryptojob.KeyID(sig.KeyID), Value: raw}
	if err := cryptojob.VerifyRequest(public, []byte(sig.canonical()), checked); err != nil {
		return suite.Version{}, refused(err)
	}
	if seen != nil && seen(sig.Nonce, now) {
		return suite.Version{}, refused(nil)
	}
	return agreed, nil
}

// keyOf resolves a key id to the one key the peer list and key store hold under it.
func keyOf(keys cryptojob.PublicKeys, kid string) (cryptojob.PublicKey, error) {
	if keys == nil {
		return cryptojob.PublicKey{}, refused(nil)
	}
	public, ok := keys.ByID(cryptojob.KeyID(kid))
	if !ok {
		return cryptojob.PublicKey{}, refused(&cryptojob.Refusal{
			Job: suite.JobSignRequest, KeyID: cryptojob.KeyID(kid), Err: cryptojob.ErrKeyNotFound,
			Reason: "the request names a key this server does not hold; check the peer list and the key store",
		})
	}
	return public, nil
}

// fresh says whether the body hash matches and the time is within sixty seconds of now, either way.
func fresh(sig Signature, body []byte, now time.Time) bool {
	if hash, err := bodyHash(body); err != nil || sig.BodyHash != hash {
		return false
	}
	issued := time.Unix(sig.Issued, 0)
	return now.Sub(issued) <= clockTolerance && issued.Sub(now) <= clockTolerance
}

// SetHeaders writes the signature into its header as JSON and the plain suite version beside it for diagnostics.
func (s Signature) SetHeaders(h http.Header) error {
	encoded, err := json.Marshal(s)
	if err != nil {
		return err
	}
	h.Set(HeaderSignature, string(encoded))
	if s.Suite != "" {
		h.Set(HeaderSuite, s.Suite)
	}
	return nil
}

// SignatureOf reads the signature from its header. The Baori-Suite header is never read.
func SignatureOf(h http.Header) (Signature, bool) {
	var sig Signature
	if json.Unmarshal([]byte(h.Get(HeaderSignature)), &sig) != nil {
		return Signature{}, false
	}
	return sig, true
}

// canonical is the signed text: method, path, body hash, issued, nonce, "suite:" and the suite, "kid:" and the key id,
// joined with a newline (FR-51), so neither the suite nor the key id can change in transit.
func (s Signature) canonical() string {
	return strings.Join([]string{
		s.Method, s.Path, s.BodyHash, strconv.FormatInt(s.Issued, 10), s.Nonce, "suite:" + s.Suite, "kid:" + s.KeyID,
	}, "\n")
}

// bodyHash is the lowercase hex digest of the body through the digest job (SHA-256).
func bodyHash(body []byte) (string, error) {
	sum, err := digest(body)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(sum), nil
}

// requestRefusal is a refused request: ErrRefused under errors.Is, and the crypto refusal it carries, if any.
type requestRefusal struct{ cause error }

func refused(cause error) error { return requestRefusal{cause: cause} }

func (r requestRefusal) Error() string {
	if r.cause == nil {
		return ErrRefused.Error()
	}
	return r.cause.Error()
}

func (r requestRefusal) Unwrap() []error {
	if r.cause == nil {
		return []error{ErrRefused}
	}
	return []error{ErrRefused, r.cause}
}

// agreeFor is version agreement on the receiving side (FR-24, FR-55): the sender's suite must be at or above this
// server's own floor, never a floor read from the other side, and the agreed version is the older of the two. A
// missing or unreadable suite is below the floor.
func agreeFor(job suite.Job, theirs string) (suite.Version, error) {
	own, err := loadSuite()
	if err != nil {
		return suite.Version{}, refused(&cryptojob.Refusal{
			Job: job, Err: cryptojob.ErrBelowFloor,
			Reason: "this server's crypto suite does not load; use the shipped suite",
		})
	}
	strictMu.RLock()
	strict := strictSetting
	strictMu.RUnlock()
	agreed, err := version.Agree(own.Version, version.Floor(own, strict), theirs)
	if r := (*cryptojob.Refusal)(nil); errors.As(err, &r) {
		r.Job = job // the job the refused exchange runs under: a request signature or the enrolment proof
	}
	if err != nil {
		return suite.Version{}, refused(err)
	}
	return agreed, nil
}

// The customer's stricter setting the guard applied at start (FR-35): its floor raises the floor agreement holds a
// sender to. Nil is the release floor.
//
//nolint:gochecknoglobals // set once at start-up by the crypto wiring
var (
	strictMu      sync.RWMutex
	strictSetting *stricter.Setting
)

// SetStricter gives version agreement the customer's stricter setting, so a higher floor is held on every request.
func SetStricter(st *stricter.Setting) {
	strictMu.Lock()
	defer strictMu.Unlock()
	strictSetting = st
}

// NonceSeen records a one-time number at a time and says whether it was seen before. A repeated number is a replay.
type NonceSeen func(nonce string, now time.Time) bool

// NonceGuard remembers the one-time numbers it has seen with the time each was first seen, so a replay is refused. It
// stays bounded: a number older than the clock tolerance is evicted, since a request that old is already refused by the
// clock check, so it can never replay in its window.
type NonceGuard struct {
	mu   sync.Mutex
	seen map[string]time.Time
}

// NewNonceGuard returns an empty guard.
func NewNonceGuard() *NonceGuard {
	return &NonceGuard{seen: map[string]time.Time{}}
}

// Seen evicts numbers older than the clock tolerance, then records this number at now and returns whether it was still
// present, so an in-window replay is refused.
func (g *NonceGuard) Seen(nonce string, now time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.evict(now)
	if _, ok := g.seen[nonce]; ok {
		return true
	}
	g.seen[nonce] = now
	return false
}

func (g *NonceGuard) evict(now time.Time) {
	for number, at := range g.seen {
		if now.Sub(at) > clockTolerance {
			delete(g.seen, number)
		}
	}
}

func (g *NonceGuard) size() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.seen)
}

// ServerKeyID is the key id a connector's server key signs under: "connector:" and the lowercase hex SHA-256 (the
// digest job) of its PKIX DER, so Egret names the same key from the public key the enrol request carried.
func ServerKeyID(public crypto.PublicKey) (string, error) {
	der, err := x509.MarshalPKIXPublicKey(public)
	if err != nil {
		return "", err
	}
	return serverKeyIDOf(der)
}

func serverKeyIDOf(der []byte) (string, error) {
	sum, err := digest(der)
	if err != nil {
		return "", err
	}
	return "connector:" + hex.EncodeToString(sum), nil
}

// ServerSigner returns the DSSE signer of a connector's server key under its ServerKeyID, declaring
// ecdsa-p256-sha256. A sync call is a per-request signature, so it is one ECDSA P-256 lock through the
// signing.request job (D170), the same bytes Egret checked before.
func ServerSigner(key cryptojob.PrivateKey) (dsse.Signer, error) {
	if key == nil || key.Algorithm() != cryptojob.AlgECDSAP256 {
		return nil, dsse.Refuse(dsse.CodeUnsupportedKey)
	}
	id, err := serverKeyIDOf(key.Public().Bytes)
	if err != nil {
		return nil, err
	}
	return serverSigner{id: id, key: key}, nil
}

// serverSigner signs the DSSE PAE bytes of a document with the server key through the signing.request job.
type serverSigner struct {
	id  string
	key cryptojob.PrivateKey
}

// KeyID returns the keyid every signature of this signer names.
func (s serverSigner) KeyID() string { return s.id }

// Sign signs the PAE bytes of the exact payload and returns the envelope JSON with one ASN.1 DER signature.
func (s serverSigner) Sign(pt dsse.PayloadType, payload []byte) ([]byte, error) {
	if pt == "" {
		return nil, errors.New("name the payload type of the document to sign")
	}
	signed, err := signRequest(s.key, dsse.PAE(string(pt), payload))
	if err != nil {
		return nil, err
	}
	return json.Marshal(dsse.Envelope{
		PayloadType: string(pt),
		Payload:     base64.StdEncoding.EncodeToString(payload),
		Signatures:  []dsse.Signature{{KeyID: s.id, Sig: base64.StdEncoding.EncodeToString(signed.Value)}},
	})
}

// ServerKey returns the key entry Egret pins a connector's server public key under, so it verifies the sync calls the
// connector signs.
func ServerKey(public crypto.PublicKey) (dsse.Key, error) {
	id, err := ServerKeyID(public)
	if err != nil {
		return dsse.Key{}, err
	}
	return dsse.Key{ID: id, Scheme: dsse.SchemeECDSAP256SHA256, Public: public}, nil
}

// SignDocument signs one C9 document as a DSSE envelope with its payload type: the exact JSON bytes of the document,
// whose freshness the caller set, are the signed payload. It gives the envelope JSON.
func SignDocument(signer dsse.Signer, pt dsse.PayloadType, document any) ([]byte, error) {
	if signer == nil {
		return nil, dsse.Refuse(dsse.CodeWrongKey)
	}
	payload, err := json.Marshal(document)
	if err != nil {
		return nil, err
	}
	return signer.Sign(pt, payload)
}

// VerifySyncCall is the Egret side of one sync call: the envelope is checked under the connector's server key with the
// sync-call payload type (a compact JWS is jws-refused with a sentence telling the operator to update the connector),
// then its shape, its window with 60 seconds of skew, a nonce seen before and a sequence not above the last accepted
// for the enrolment. It gives the sync body and the ledger with the call recorded; on a refusal the ledger is
// unchanged.
func VerifySyncCall(server dsse.Key, raw []byte, enrolment string, ledger Ledger, now time.Time) (SyncBody, Ledger,
	error,
) {
	var body SyncBody
	verified, err := verifyUnder([]dsse.Key{server}, dsse.PayloadTypeC9SyncCall, string(raw), now, &body)
	if err != nil {
		return SyncBody{}, ledger, err
	}
	if body.ContractVersion != ContractVersion {
		return SyncBody{}, ledger, ErrContractVersion
	}
	if err := ledger.Admit(enrolment, verified, now); err != nil {
		return SyncBody{}, ledger, err
	}
	return body, ledger.Record(enrolment, verified, now), nil
}
