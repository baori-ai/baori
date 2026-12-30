package location

import (
	"errors"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// eventGateOperation is the audit event of the operations route.
const eventGateOperation = "gate-operation"

// The outcomes an operation's audit line names. An operation that reaches the cloud has two lines: asked before its
// effect, so nothing is done that is on no record, and its end before the answer. A refusal has one.
const (
	auditAsked   = "asked"
	auditRefused = "refused"
	auditFailed  = "failed"
	auditPartly  = "partly-done"
)

// OperationRecord is one audit line of a gate operation: what was asked where, whose key signed, the digest of the
// signed request and how it ended. It holds no key material, ARN, driver text or run content.
type OperationRecord struct {
	At          time.Time  `json:"at"`
	Event       string     `json:"event"`
	Operation   string     `json:"operation"`
	Server      string     `json:"server,omitempty"`
	Location    string     `json:"location,omitempty"`
	Environment string     `json:"environment,omitempty"`
	Signer      SignerKind `json:"signer"`
	KeyID       string     `json:"key_id,omitempty"`
	Person      string     `json:"person,omitempty"`
	Digest      string     `json:"digest"`
	Code        string     `json:"code,omitempty"`
	Outcome     string     `json:"outcome"`
}

// Operation appends one gate operation as a single line, in UTC. With no log it is an error, as the gate does nothing
// that is on no record.
func (a *AuditLog) Operation(record OperationRecord) error {
	if a == nil || a.W == nil {
		return errors.New("location: the gate has no audit log")
	}
	record.At, record.Event = record.At.UTC(), eventGateOperation
	return chain.WriteLine(&a.mu, a.W, record, "a gate operation record")
}

// auditName is an operation's name as the audit keeps it: a name the gate does not offer is cut short.
func auditName(operation string) string {
	const longest = 64
	if len(operation) > longest {
		return operation[:longest]
	}
	return operation
}
