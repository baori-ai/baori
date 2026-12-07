package settings

import (
	"crypto/sha256"
	"encoding/hex"
	"sync"
)

// The chain verdicts of a config version against the one applied.
const (
	// Accept: the version is the next link of the chain and may apply.
	Accept = "accept"
	// AlreadyApplied: the version is the one applied, sent again; it answers already-applied and applies nothing.
	AlreadyApplied = "already-applied"
	// Stale: the sequence is at or below the one applied (config-sequence-stale).
	Stale = "config-sequence-stale"
	// Broken: the previous digest does not name the version applied (config-chain-broken).
	Broken = "config-chain-broken"
)

// DigestOf is the digest of a config version: SHA-256 over its exact signed payload bytes, sha256:<64 hex>. The next
// version's previous names it.
func DigestOf(payload []byte) string {
	sum := sha256.Sum256(payload)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// Next is the chain verdict of a version with a sequence, a previous digest ("" when absent) and its own digest,
// against the version applied for its agent and environment (found false when none is). The same digest again is
// already applied; a sequence at or below the applied one is stale; a higher one, a skipped one included, links only
// when its previous names the applied digest. With nothing applied the first version this server sees starts the
// chain, whatever its sequence, since a new server or a lost folder has no head to name.
func Next(applied Applied, found bool, sequence int64, previous, digest string) string {
	switch {
	case !found:
		return Accept
	case digest == applied.Digest:
		return AlreadyApplied
	case sequence <= applied.Sequence:
		return Stale
	case previous != applied.Digest:
		return Broken
	}
	return Accept
}

// Locks hold one lock per agent and environment, so the sequence, chain and apply of one stream run as one step while
// other streams go on. The zero value is ready.
type Locks struct {
	mu    sync.Mutex
	locks map[string]*sync.Mutex
}

// Lock takes the lock of an agent in an environment and gives the function that releases it.
func (l *Locks) Lock(agent, environment string) func() {
	l.mu.Lock()
	if l.locks == nil {
		l.locks = map[string]*sync.Mutex{}
	}
	key := appliedKey(agent, environment)
	one, ok := l.locks[key]
	if !ok {
		one = &sync.Mutex{}
		l.locks[key] = one
	}
	l.mu.Unlock()
	one.Lock()
	return one.Unlock
}
