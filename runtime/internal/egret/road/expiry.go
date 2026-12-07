package road

import (
	"crypto/sha256"
	"encoding/hex"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// The time rules of a pinned road request (rollback and pull, INV-7) and of a location request, the view-link pattern:
// it lives at most requestLife after it was issued, and the server allows RequestSkew of clock difference either way.
const (
	requestLife = 5 * time.Minute
	RequestSkew = 5 * time.Second
)

// The audit events of the pinned road requests.
const (
	eventPullAccepted     = "pull-accepted"
	eventRollbackAccepted = "rollback-accepted"
)

// InWindow reports whether a request issued and expiring at these times may still be used at now: it must expire
// after it was issued and at most requestLife later, be issued no more than RequestSkew ahead of now, and be read no
// more than RequestSkew after it expired.
func InWindow(issuedAt, expiresAt contract.UtcTime, now time.Time) bool {
	issued, issuedErr := time.Parse(time.RFC3339Nano, string(issuedAt))
	expires, expiresErr := time.Parse(time.RFC3339Nano, string(expiresAt))
	switch {
	case issuedErr != nil || expiresErr != nil:
		return false
	case !expires.After(issued) || expires.Sub(issued) > requestLife:
		return false
	case issued.After(now.Add(RequestSkew)) || now.After(expires.Add(RequestSkew)):
		return false
	}
	return true
}

// requestDigest is the sha256 digest of a signed request document, the digest the audit and the pulled mark name.
func requestDigest(payload []byte) string {
	sum := sha256.Sum256(payload)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// audited appends one audit record of an accepted request: the event, the first signer key, the request digest and
// the time. A nil log records nothing; a log that cannot be written never undoes the request.
func audited(log *chain.AuditLog, now seams.Now, event string, signed seams.SignedBy, digest string) {
	if log == nil {
		return
	}
	record := chain.AuditRecord{At: now(), Event: event, Digest: digest}
	if len(signed.KeyIDs) > 0 {
		record.KeyID = signed.KeyIDs[0]
	}
	_ = log.Record(record)
}
