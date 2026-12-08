package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/auditfeed"
)

// standInCompany is the company the stand-in's audit batches name unless BAORI_STANDIN_COMPANY sets another (a
// lowercase ULID, as Egret writes it).
const standInCompany = "01m89htrxp29v1q0swgp814fr5"

// auditFeed is what the stand-in does with audit delivery: it lays Egret's audit batch on its sync replies, first a
// valid batch, then the same batch again, then one whose first event does not follow the chain, and keeps the
// confirmation and the refusal the connector reported back, for the compose proof to read at /stand-in/audit.
type auditFeed struct {
	company      string
	sent         int
	confirmation json.RawMessage
	refusal      json.RawMessage
}

// auditHash is the event hash as Egret's ChainHasher writes it: SHA-256 of the RFC 8785 form of the hashed fields.
// The fields hold only strings, integers and nulls, so the form is the sorted-key compact JSON.
func auditHash(company string, event egret.AuditEvent) string {
	codes := any(nil)
	if len(event.Codes) > 0 {
		codes = event.Codes
	}
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(map[string]any{
		"company": company, "sequence": event.Sequence, "recorded_at": event.RecordedAt, "code": event.Code,
		"actor_kind": event.ActorKind, "actor_id": event.ActorID, "subject_kind": event.SubjectKind,
		"subject_id": event.SubjectID, "object_kind": event.ObjectKind, "object_id": event.ObjectID,
		"reason": event.Reason, "codes": codes, "previous_hash": event.PreviousHash,
	})
	sum := sha256.Sum256(bytes.TrimRight(out.Bytes(), "\n"))
	return hex.EncodeToString(sum[:])
}

// auditGenesis is the previous hash of a company's first event: SHA-256 of "egret-audit-genesis:" and the company.
func auditGenesis(company string) string {
	sum := sha256.Sum256([]byte("egret-audit-genesis:" + company))
	return hex.EncodeToString(sum[:])
}

func text(value string) *string { return &value }

// auditEvents makes two chained events from the given first sequence and previous hash, hashed as Egret hashes them.
func auditEvents(company string, first int64, previous string) []egret.AuditEvent {
	events := []egret.AuditEvent{
		{
			ULID: "01m9bd4zr4n0xexzv89d5yhns6", Sequence: first, RecordedAt: "2026-12-08T10:00:00.000000Z",
			Code: "agent.installed", ActorKind: "user", ActorID: text("01m9bd4zr4n0xexzv89d5yhns7"),
			SubjectKind: "agent", SubjectID: "01m9bd4zr4n0xexzv89d5yhns8",
		},
		{
			ULID: "01m9bd4zr4n0xexzv89d5yhns9", Sequence: first + 1, RecordedAt: "2026-12-08T10:00:05.123456Z",
			Code: "approval.answered", ActorKind: "user", ActorID: text("01m9bd4zr4n0xexzv89d5yhns7"),
			SubjectKind: "approval", SubjectID: "01m9bd4zr4n0xexzv89d5yhnsa", ObjectKind: text("agent"),
			ObjectID: text("01m9bd4zr4n0xexzv89d5yhns8"), Reason: text("approved"), Codes: []string{"risk-high"},
		},
	}
	for i := range events {
		events[i].PreviousHash = previous
		events[i].Hash = auditHash(company, events[i])
		previous = events[i].Hash
	}
	return events
}

// batch gives the audit block for the next sync: batch one, then batch one again, then a batch that skips the chain
// (its first event names a previous hash that is not the stored last one), then nothing.
func (f *auditFeed) batch() json.RawMessage {
	company := or(f.company, standInCompany)
	var events []egret.AuditEvent
	switch f.sent {
	case 0, 1:
		events = auditEvents(company, 1, auditGenesis(company))
	case 2:
		events = auditEvents(company, 3, auditGenesis("not-the-stored-chain"))
	default:
		return nil
	}
	f.sent++
	first, last := events[0].Sequence, events[len(events)-1].Sequence
	raw, _ := json.Marshal(egret.AuditBatch{
		ContractVersion: egret.AuditBatchVersion, Answer: "events", Company: company, FirstSequence: &first,
		LastSequence: &last, SettingsVersion: 1, Events: events,
	})
	return raw
}

// lay puts the next audit batch on a reply. A reply that is not an object is left as it is.
func (f *auditFeed) lay(reply []byte) ([]byte, error) {
	batch := f.batch()
	if batch == nil {
		return reply, nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(reply, &fields); err != nil {
		return nil, err
	}
	fields["audit"] = batch
	return json.Marshal(fields)
}

// note keeps the audit confirmation, or the refusal, the connector reported in the observed state it just sent.
func (f *auditFeed) note(observed json.RawMessage) {
	var state struct {
		Confirmation json.RawMessage `json:"audit_confirmation"`
	}
	if json.Unmarshal(observed, &state) != nil || len(state.Confirmation) == 0 || string(state.Confirmation) == "null" {
		return
	}
	var kind struct {
		Refused string `json:"refused"`
	}
	_ = json.Unmarshal(state.Confirmation, &kind)
	if kind.Refused != "" {
		f.refusal = state.Confirmation
		return
	}
	f.confirmation = state.Confirmation
}

// auditReport is GET /stand-in/audit: how many batches were sent, the last confirmation and the last refusal reported,
// and whether that confirmation's signature verifies under the enrolled connector's key.
func (s *standIn) auditReport(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"sent": s.audit.sent, "confirmation": s.audit.confirmation, "refusal": s.audit.refusal,
		"verified": verified(s.connectorKey(), s.audit.confirmation),
	})
}

// verified says whether a confirmation's signature verifies under the connector's P-256 server key over the bytes
// auditfeed.ConfirmationBytes gives, as Egret checks it; no key or no confirmation verifies nothing.
func verified(key *dsse.Key, raw json.RawMessage) bool {
	var c egret.AuditConfirmation
	if key == nil || json.Unmarshal(raw, &c) != nil {
		return false
	}
	public, ok := key.Public.(*ecdsa.PublicKey)
	signature, err := base64.RawURLEncoding.DecodeString(c.Signature)
	if !ok || err != nil || c.Signature == "" {
		return false
	}
	server := cryptojob.FromECDSAPublic(public, "")
	return cryptojob.VerifyRequest(server, auditfeed.ConfirmationBytes(c),
		cryptojob.Signature{KeyID: server.ID, Value: signature}) == nil
}
