package chain

import (
	"encoding/json"
	"fmt"
	"io"
	"sync"
	"time"
)

// The audit events of the chain: a trust policy accepted or refused, break glass used, an approval statement accepted
// or refused, an erase request taken, and a release refused.
const (
	EventPolicyAccepted   = "policy-accepted"
	EventPolicyRefused    = "policy-refused"
	EventBreakGlass       = "break-glass"
	EventApprovalAccepted = "approval-accepted"
	EventApprovalRefused  = "approval-refused"
	EventEraseRequest     = "erase-request"
	EventReleaseRefused   = "release-refused"
)

// AuditRecord is one audit line on the server's state volume: when, the event, the refusal code if any, the key id
// that signed, the person's pseudonymous id and the digest of the document. It never holds key material, personal
// data or a body's contents.
type AuditRecord struct {
	At     time.Time `json:"at"`
	Event  string    `json:"event"`
	Code   string    `json:"code,omitempty"`
	KeyID  string    `json:"key_id,omitempty"`
	Person string    `json:"person,omitempty"`
	Digest string    `json:"digest,omitempty"`
}

// AuditLog appends audit records as JSON lines to one writer, such as an append-only file on the state volume.
type AuditLog struct {
	W  io.Writer
	mu sync.Mutex
}

// Record appends one record as a single line, in UTC.
func (a *AuditLog) Record(record AuditRecord) error {
	line := record
	line.At = record.At.UTC()
	raw, err := json.Marshal(line)
	if err != nil {
		return fmt.Errorf("encoding an audit record: %w", err)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, err := a.W.Write(append(raw, '\n')); err != nil {
		return fmt.Errorf("writing an audit record: %w", err)
	}
	return nil
}
