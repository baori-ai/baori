package chain

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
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
	// Stored is the signed request or statement the record keeps, exactly as it arrived, so the record is the proof
	// (FR-14), as text. A record that holds one is written with both Baori locks over the record. The stored document
	// keeps the one lock its signer's hardware allows (C4); the record's key_id names that signer.
	Stored string `json:"stored,omitempty"`
}

// PayloadTypeAuditRecord is the payload type of an audit record that stores a request or statement.
const PayloadTypeAuditRecord dsse.PayloadType = "application/vnd.baori.audit-record.v1+json"

// ErrAuditUnlocked is returned when a record that stores a request is written with no Baori lock signer: such a record
// is never written with one lock.
var ErrAuditUnlocked = errors.New(
	"an audit record that stores a request needs the Baori lock signer; none is set")

// AuditLog appends audit records as JSON lines to one writer, such as an append-only file on the state volume.
type AuditLog struct {
	W io.Writer
	// Locks signs a record that stores a request or statement with both long-lived locks of one generation
	// (dsse.NewLockSigner). A record that stores nothing is written as a plain line.
	Locks dsse.Signer
	mu    sync.Mutex
}

// Record appends one record as a single line, in UTC. A record that stores a request or statement is written as a
// DSSE envelope over the record, signed with both locks; with no lock signer it is refused, never written with one
// lock.
func (a *AuditLog) Record(record AuditRecord) error {
	line := record
	line.At = record.At.UTC()
	if record.Stored == "" {
		return WriteLine(&a.mu, a.W, line, "an audit record")
	}
	if a.Locks == nil {
		return ErrAuditUnlocked
	}
	payload, err := json.Marshal(line)
	if err != nil {
		return fmt.Errorf("encoding an audit record: %w", err)
	}
	envelope, err := a.Locks.Sign(PayloadTypeAuditRecord, payload)
	if err != nil {
		return fmt.Errorf("signing an audit record: %w", err)
	}
	return WriteLine(&a.mu, a.W, json.RawMessage(envelope), "an audit record")
}

// ReadStored checks one line of the audit log that stores a request or statement under Baori's key records, by the
// two-lock rule at now, and gives the record and the generation whose locks signed it. A line signed by one lock, by
// a generation the records do not hold, or changed after it was written is refused with its dsse code.
func ReadStored(line []byte, keys *dsse.KeySet, now time.Time) (AuditRecord, string, error) {
	payload, generation, err := dsse.VerifyLocks(line, PayloadTypeAuditRecord, keys, now)
	if err != nil {
		return AuditRecord{}, "", err
	}
	var record AuditRecord
	if err := json.Unmarshal(payload, &record); err != nil {
		return AuditRecord{}, "", dsse.Refuse(dsse.CodeMalformedEnvelope)
	}
	return record, generation, nil
}

// WriteLine appends v as one JSON line to w, one writer at a time under mu. An error names what was written, never
// its contents.
func WriteLine(mu *sync.Mutex, w io.Writer, v any, what string) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("encoding %s: %w", what, err)
	}
	mu.Lock()
	defer mu.Unlock()
	if _, err := w.Write(append(raw, '\n')); err != nil {
		return fmt.Errorf("writing %s: %w", what, err)
	}
	return nil
}
