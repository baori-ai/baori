package egret

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
)

// clockTolerance is how far an outbound request's time may be from the verifier's clock, either way.
const clockTolerance = 60 * time.Second

// Signature is the detached signature over a request between two runtimes' calls between agents: the method, the
// path, the body SHA-256, the time and a one-time number, signed with the server key. It travels in headers beside the
// request. The connector's sync call to Egret does not use it: that call is a DSSE envelope (SignDocument).
type Signature struct {
	Method   string `json:"method"`
	Path     string `json:"path"`
	BodyHash string `json:"body_hash"`
	Issued   int64  `json:"issued"`
	Nonce    string `json:"nonce"`
	Value    string `json:"value"`
}

// SignRequest signs the method, path, body hash, time and one-time number with the server key, and gives the detached
// signature.
func SignRequest(key *ecdsa.PrivateKey, method, path string, body []byte, issued time.Time,
	nonce string,
) (Signature, error) {
	sig := Signature{Method: method, Path: path, BodyHash: bodyHash(body), Issued: issued.Unix(), Nonce: nonce}
	digest := sha256.Sum256([]byte(sig.canonical()))
	value, err := ecdsa.SignASN1(rand.Reader, key, digest[:])
	if err != nil {
		return Signature{}, err
	}
	sig.Value = base64.StdEncoding.EncodeToString(value)
	return sig, nil
}

// VerifyRequest refuses a request whose body hash does not match, whose clock is more than sixty seconds off, whose
// one-time number was seen before, or whose signature does not verify under the server key.
func VerifyRequest(public *ecdsa.PublicKey, sig Signature, body []byte, now time.Time, seen NonceSeen) error {
	if sig.BodyHash != bodyHash(body) {
		return ErrRefused
	}
	issued := time.Unix(sig.Issued, 0)
	if now.Sub(issued) > clockTolerance || issued.Sub(now) > clockTolerance {
		return ErrRefused
	}
	raw, err := base64.StdEncoding.DecodeString(sig.Value)
	if err != nil {
		return ErrRefused
	}
	digest := sha256.Sum256([]byte(sig.canonical()))
	if !ecdsa.VerifyASN1(public, digest[:], raw) {
		return ErrRefused
	}
	if seen != nil && seen(sig.Nonce, now) {
		return ErrRefused
	}
	return nil
}

func (s Signature) canonical() string {
	return strings.Join([]string{s.Method, s.Path, s.BodyHash, strconv.FormatInt(s.Issued, 10), s.Nonce}, "\n")
}

func bodyHash(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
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

// ServerKeyID is the key id a connector's server key signs under: "connector:" and the lowercase hex SHA-256 of its
// PKIX DER, so Egret names the same key from the public key the enrol request carried.
func ServerKeyID(public crypto.PublicKey) (string, error) {
	der, err := x509.MarshalPKIXPublicKey(public)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(der)
	return "connector:" + hex.EncodeToString(sum[:]), nil
}

// ServerSigner returns the DSSE signer of a connector's server key under its ServerKeyID, declaring ecdsa-p256-sha256.
func ServerSigner(key *ecdsa.PrivateKey) (dsse.Signer, error) {
	if key == nil {
		return nil, dsse.Refuse(dsse.CodeUnsupportedKey)
	}
	id, err := ServerKeyID(key.Public())
	if err != nil {
		return nil, err
	}
	return dsse.NewSigner(id, dsse.SchemeECDSAP256SHA256, key)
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
