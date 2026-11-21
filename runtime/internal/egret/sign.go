package egret

import (
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strconv"
	"strings"
	"sync"
	"time"
)

// clockTolerance is how far an outbound request's time may be from the verifier's clock, either way.
const clockTolerance = 60 * time.Second

// Signature is the detached signature over a request: the method, the path, the body SHA-256, the time and a one-time
// number, signed with the server key. It travels in headers beside the request, never inside the body.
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
