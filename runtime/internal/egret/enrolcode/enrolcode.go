// Package enrolcode is the Egret side of connector enrolment (Egret build-brief section 36): a single-use enrolment
// code per environment, kept only as its hash, that expires after minutes, is refused past a per-environment attempt
// limit, and leaves an audit record for every refusal. A redeemed code only opens a pending enrolment; it completes
// once a person confirms both fingerprints match. The stand-in Egret uses it, and Egret's own service follows it.
package enrolcode

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/keys"
)

// The defaults: a code lives fifteen minutes and an environment may try five codes in fifteen minutes.
const (
	DefaultTTL      = 15 * time.Minute
	DefaultAttempts = 5
	DefaultWindow   = 15 * time.Minute
)

// ErrUnknown refuses a code that was never issued for the environment.
var ErrUnknown = egret.Refusal{Code: "enrol-code-unknown"}

// Audit is one refusal or completion record: when, which environment, and the code, never the enrolment code.
type Audit struct {
	At          time.Time
	Environment string
	Code        string
}

type issued struct {
	environment string
	expires     time.Time
	used        bool
}

// Pending is a redeemed code waiting for the person to confirm both fingerprints.
type Pending struct {
	Environment string
	PublicKey   string
	Confirmed   bool
}

// Registry keeps the issued codes by hash, the attempts per environment, the pending enrolments and the audit.
type Registry struct {
	mu       sync.Mutex
	ttl      time.Duration
	attempts int
	window   time.Duration
	codes    map[string]*issued
	tries    map[string][]time.Time
	pending  map[string]*Pending
	audit    []Audit
}

// New returns a registry with the default expiry and attempt limit.
func New() *Registry {
	return &Registry{
		ttl: DefaultTTL, attempts: DefaultAttempts, window: DefaultWindow,
		codes: map[string]*issued{}, tries: map[string][]time.Time{}, pending: map[string]*Pending{},
	}
}

// Issue makes a fresh code for an environment at now and keeps only its hash. The code is shown once, to the person
// installing the connector.
func (r *Registry) Issue(environment string, now time.Time) string {
	raw := make([]byte, 16)
	_, _ = rand.Read(raw)
	code := hex.EncodeToString(raw)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.codes[keys.Hash(code)] = &issued{environment: environment, expires: now.Add(r.ttl)}
	return code
}

// Redeem spends a code for an environment with the connector's public key: refused past the attempt limit, for a code
// never issued to the environment, an expired code or a used one, each with an audit record. A good code becomes a
// pending enrolment and can never be used again.
func (r *Registry) Redeem(environment, code, publicKey string, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.allow(environment, now) {
		return r.refuse(environment, now, egret.ErrCodeRateLimited)
	}
	found, ok := r.codes[keys.Hash(code)]
	switch {
	case !ok || found.environment != environment:
		return r.refuse(environment, now, ErrUnknown)
	case found.used:
		return r.refuse(environment, now, egret.ErrCodeUsed)
	case !now.Before(found.expires):
		return r.refuse(environment, now, egret.ErrCodeExpired)
	}
	found.used = true
	r.pending[environment] = &Pending{Environment: environment, PublicKey: publicKey}
	r.audit = append(r.audit, Audit{At: now, Environment: environment, Code: "enrol-pending"})
	return nil
}

func (r *Registry) allow(environment string, now time.Time) bool {
	kept := r.tries[environment][:0]
	for _, at := range r.tries[environment] {
		if now.Sub(at) < r.window {
			kept = append(kept, at)
		}
	}
	r.tries[environment] = append(kept, now)
	return len(kept) < r.attempts
}

func (r *Registry) refuse(environment string, now time.Time, refusal egret.Refusal) error {
	r.audit = append(r.audit, Audit{At: now, Environment: environment, Code: refusal.Code})
	return refusal
}

// Confirm completes a pending enrolment only when both fingerprints the person read match the connector's server key
// and the document key; anything else is refused with fingerprint-mismatch and the enrolment stays pending.
func (r *Registry) Confirm(environment, serverFP, documentFP, expectServer, expectDocument string,
	now time.Time,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	pending, ok := r.pending[environment]
	if !ok {
		return r.refuse(environment, now, ErrUnknown)
	}
	if serverFP != expectServer || documentFP != expectDocument {
		return r.refuse(environment, now, egret.ErrFingerprintMismatch)
	}
	pending.Confirmed = true
	r.audit = append(r.audit, Audit{At: now, Environment: environment, Code: "enrol-complete"})
	return nil
}

// Enrolment gives the pending or completed enrolment of an environment.
func (r *Registry) Enrolment(environment string) (Pending, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	pending, ok := r.pending[environment]
	if !ok {
		return Pending{}, false
	}
	return *pending, true
}

// Audit gives the audit records so far.
func (r *Registry) Audit() []Audit {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Audit(nil), r.audit...)
}

// Stored gives the keys the codes are stored under, so a test proves no code is kept in the clear.
func (r *Registry) Stored() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	stored := make([]string, 0, len(r.codes))
	for hash := range r.codes {
		stored = append(stored, hash)
	}
	return stored
}
