package egret

import (
	"bytes"
	"encoding/json"
)

// EgretStatement is Egret's business facts for one server (AF-D113, AF-D125), the protocol/egret-statement.json
// shape: who it is for, the company's state, the permission snapshot of each environment, the console sign-in identity
// when a person is signing in, where Egret's audit log stood, and the freshness inside the signed bytes. The server
// records and shows it; nothing in it starts, stops or changes a release, so it carries no release digest, desired
// state or calls. It travels as a DSSE envelope with payload type application/vnd.baori.c9.egret-statement.v1+json
// signed by Egret's statement key, verified before it is read.
type EgretStatement struct {
	Audience        StatementAudience             `json:"audience"`
	CompanyState    string                        `json:"company_state"`
	Permissions     map[string]PermissionSnapshot `json:"permissions,omitempty"`
	SignIn          json.RawMessage               `json:"sign_in,omitempty"`
	AuditCheckpoint AuditCheckpoint               `json:"audit_checkpoint"`
	Freshness
	ContractVersion string `json:"contract_version"`
}

// StatementAudience is the one project and server a statement is for; any other server refuses it.
type StatementAudience struct {
	Project string `json:"project"`
	Server  string `json:"server"`
}

// AuditCheckpoint is where Egret's audit log stood when it signed a statement: a sequence that rises with every
// checkpoint, the digest of the log up to it and when it was issued.
type AuditCheckpoint struct {
	Sequence int64  `json:"sequence"`
	Digest   string `json:"digest"`
	IssuedAt string `json:"issued_at"`
}

// ReadEgretStatement decodes the verified payload of an Egret statement and refuses one carrying a field the closed
// schema does not name, such as a release digest, calls or a desired state, one on another contract version, one
// whose audit checkpoint is not a sequence of 1 or more with a digest a writer writes, and one with no company state.
func ReadEgretStatement(payload []byte) (EgretStatement, error) {
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	var statement EgretStatement
	if err := decoder.Decode(&statement); err != nil {
		return EgretStatement{}, ErrRefused
	}
	checkpoint := statement.AuditCheckpoint
	if statement.ContractVersion != ContractVersion || statement.CompanyState == "" ||
		checkpoint.Sequence < 1 || checkpoint.Sequence > maxSequence || !digestPattern.MatchString(checkpoint.Digest) {
		return EgretStatement{}, ErrRefused
	}
	return statement, nil
}
