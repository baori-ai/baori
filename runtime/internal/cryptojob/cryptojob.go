// Package cryptojob is the one door to cryptography in the runtime (FR-44). Callers ask for a job (sign, verify,
// seal, open, mac, keyed digest, derive a key, digest); the crypto suite names the algorithm each job uses, and the
// drivers in cryptojob/drivers do the work through Go's crypto packages. Nothing outside this tree imports a
// crypto/* algorithm package. This package imports nothing from dsse, egret or memory; they import it.
//
// The job functions below are frozen signatures. Their bodies ask engine, which is notBuilt until jobs.go sets the
// real one from its init function, so callers compile and get ErrNotBuilt until then.
package cryptojob

import (
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
)

// The sentinels every refusal wraps, matched with errors.Is.
var (
	ErrNotBuilt         = errors.New("this crypto job is not built yet")
	ErrUnknownAlgorithm = errors.New("the algorithm is not one this build knows")
	ErrUnknownCipher    = errors.New("the sealed value names a cipher this build does not know")
	ErrKeyNotFound      = errors.New("the key id is not in the key store")
	ErrNotAnnounced     = errors.New("the key is not announced yet")
	ErrWrongKey         = errors.New("the key does not match")
	ErrBadSignature     = errors.New("the signature does not verify")
	ErrBelowFloor       = errors.New("the suite version is below the floor")
)

// Refusal is a crypto refusal. Its Error is one actionable sentence naming the job and the key id only, never key
// material, a sealed value or a plaintext. Err is the sentinel it wraps.
type Refusal struct {
	Job    suite.Job
	KeyID  KeyID
	Reason string
	Err    error
}

// Error prints the job, the key id when known, and the reason.
func (r *Refusal) Error() string {
	if r.KeyID == "" {
		return fmt.Sprintf("The %s job refused: %s.", r.Job, r.Reason)
	}
	return fmt.Sprintf("The %s job refused key %s: %s.", r.Job, r.KeyID, r.Reason)
}

// Unwrap gives the sentinel, so errors.Is(err, ErrBadSignature) works.
func (r *Refusal) Unwrap() error { return r.Err }

// Signature is one signature and the id of the key that made it. The algorithm and generation come from the key
// record, never from the signature.
type Signature struct {
	KeyID KeyID
	Value []byte
}

// KeyRing gives the sealing job its keys: the current one to seal with, any one by id to open with, and the legacy
// keys an untagged value is tried against, in order.
type KeyRing interface {
	Current(now time.Time) (SecretKey, error)
	ByID(id KeyID) (SecretKey, error)
	Legacy() []SecretKey
}

// PublicKeys resolves a key id to exactly one public key.
type PublicKeys interface {
	ByID(id KeyID) (PublicKey, bool)
}

// Opened says how a sealed value was opened. Stale is true when the value is legacy, under a key that is not the
// current one, or under a stillAccepted cipher, so the caller seals it again.
type Opened struct {
	Legacy   bool
	CipherID byte
	KeyID    KeyID
	Stale    bool
}

// engine does the jobs. jobs.go sets the real one.
type engine interface {
	sign(job suite.Job, k PrivateKey, msg []byte) (Signature, error)
	verify(job suite.Job, k PublicKey, msg []byte, s Signature) error
	seal(ring KeyRing, now time.Time, plaintext, context []byte) ([]byte, error)
	open(ring KeyRing, now time.Time, sealed, context []byte) ([]byte, Opened, error)
	mac(job suite.Job, k SecretKey, msg []byte) ([]byte, error)
	deriveKey(secret SecretKey, salt []byte, info string, n int) ([]byte, error)
	digest(msg []byte) ([]byte, error)
	newSigningKey(job suite.Job, alg, generation string, r io.Reader) (PrivateKey, []byte, error)
	parsePrivate(alg string, private []byte, generation string) (PrivateKey, error)
}

var jobs engine = notBuilt{} //nolint:gochecknoglobals // the one engine; jobs.go sets the real one at init

// Sign signs msg for job (JobSignLongLived or JobSignRequest) with k, whose algorithm the suite must accept for it.
func Sign(job suite.Job, k PrivateKey, msg []byte) (Signature, error) { return jobs.sign(job, k, msg) }

// Verify checks s over msg for job with k; s.KeyID must equal k.ID and k's algorithm must be accepted for the job.
func Verify(job suite.Job, k PublicKey, msg []byte, s Signature) error {
	return jobs.verify(job, k, msg, s)
}

// SignRequest signs a per-request message: one ECDSA P-256 lock (D170).
func SignRequest(k PrivateKey, msg []byte) (Signature, error) {
	return jobs.sign(suite.JobSignRequest, k, msg)
}

// VerifyRequest checks a per-request signature.
func VerifyRequest(k PublicKey, msg []byte, s Signature) error {
	return jobs.verify(suite.JobSignRequest, k, msg, s)
}

// Seal seals plaintext under the ring's current key in the tagged format, binding context as additional data.
func Seal(ring KeyRing, now time.Time, plaintext, context []byte) ([]byte, error) {
	return jobs.seal(ring, now, plaintext, context)
}

// Open opens a sealed value, tagged or, while the stillAccepted entry is in date, legacy.
func Open(ring KeyRing, now time.Time, sealed, context []byte) ([]byte, Opened, error) {
	return jobs.open(ring, now, sealed, context)
}

// MAC computes the suite's mac over msg with k.
func MAC(k SecretKey, msg []byte) ([]byte, error) { return jobs.mac(suite.JobMAC, k, msg) }

// KeyedDigest computes the suite's keyed digest over msg with k.
func KeyedDigest(k SecretKey, msg []byte) ([]byte, error) {
	return jobs.mac(suite.JobKeyedDigest, k, msg)
}

// DeriveKey derives n bytes from secret with the suite's kdf.
func DeriveKey(secret SecretKey, salt []byte, info string, n int) ([]byte, error) {
	return jobs.deriveKey(secret, salt, info, n)
}

// Digest computes the suite's digest of msg.
func Digest(msg []byte) ([]byte, error) { return jobs.digest(msg) }

// NewSigningKey makes a signing key of alg for job, returning the key and its private encoding for the key store.
func NewSigningKey(job suite.Job, alg, generation string, r io.Reader) (PrivateKey, []byte, error) {
	return jobs.newSigningKey(job, alg, generation, r)
}

// ParsePrivate reads a private encoding NewSigningKey returned, for the key store.
func ParsePrivate(alg string, private []byte, generation string) (PrivateKey, error) {
	return jobs.parsePrivate(alg, private, generation)
}

// notBuilt answers every job with ErrNotBuilt until jobs.go sets the real engine.
type notBuilt struct{}

// refuse builds a Refusal wrapping a sentinel.
func refuse(job suite.Job, id KeyID, err error, reason string) *Refusal {
	return &Refusal{Job: job, KeyID: id, Reason: reason, Err: err}
}

func refuseNotBuilt(job suite.Job) error {
	return refuse(job, "", ErrNotBuilt, "this build has no driver for it yet; use a build with the crypto drivers")
}

func (notBuilt) sign(job suite.Job, _ PrivateKey, _ []byte) (Signature, error) {
	return Signature{}, refuseNotBuilt(job)
}

func (notBuilt) verify(job suite.Job, _ PublicKey, _ []byte, _ Signature) error {
	return refuseNotBuilt(job)
}

func (notBuilt) seal(KeyRing, time.Time, []byte, []byte) ([]byte, error) {
	return nil, refuseNotBuilt(suite.JobSeal)
}

func (notBuilt) open(KeyRing, time.Time, []byte, []byte) ([]byte, Opened, error) {
	return nil, Opened{}, refuseNotBuilt(suite.JobSeal)
}

func (notBuilt) mac(job suite.Job, _ SecretKey, _ []byte) ([]byte, error) {
	return nil, refuseNotBuilt(job)
}

func (notBuilt) deriveKey(SecretKey, []byte, string, int) ([]byte, error) {
	return nil, refuseNotBuilt(suite.JobKDF)
}

func (notBuilt) digest([]byte) ([]byte, error) { return nil, refuseNotBuilt(suite.JobDigest) }

func (notBuilt) newSigningKey(job suite.Job, _, _ string, _ io.Reader) (PrivateKey, []byte, error) {
	return nil, nil, refuseNotBuilt(job)
}

func (notBuilt) parsePrivate(string, []byte, string) (PrivateKey, error) {
	return nil, refuseNotBuilt(suite.JobSignLongLived)
}
