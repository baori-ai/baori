package egret

import (
	"bytes"
	"encoding/json"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
)

// EgretStatement is Egret's business facts for one server (AF-D113, AF-D164), the protocol/egret-statement.json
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

// Set says whether the audience names a server. An audience with no server is no audience to check against, so a
// check against it fails closed. The project is optional: a server has one only once a trust policy in force names it.
func (a StatementAudience) Set() bool {
	return a.Server != ""
}

// Names says whether the audience a statement carries is for this one. The server must always match. The project
// must match too once this audience has one; before that, a statement for this server is accepted whatever project it
// names. An unset audience names nothing, so it never matches, not even an unset statement audience.
func (a StatementAudience) Names(got StatementAudience) bool {
	if !a.Set() || got.Server != a.Server {
		return false
	}
	return a.Project == "" || got.Project == a.Project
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

// numbers are every count and time of the runtime road blocks, none of which may be negative.
func (r RoadBlocks) numbers() []int64 {
	var numbers []int64
	if l := r.Limits; l != nil {
		numbers = append(numbers, int64(l.MaxEnvironments), int64(l.Environments))
	}
	if p := r.RemovalsPending; p != nil {
		numbers = append(numbers, int64(p.Count), p.EarliestFinalAt)
	}
	for _, f := range r.FixIt {
		numbers = append(numbers, int64(f.FailedTries))
	}
	for _, t := range r.TestEnvs {
		numbers = append(numbers, int64(t.HeldToday), int64(t.RunsToday), int64(t.Ceiling))
		for _, f := range t.FirstContact {
			numbers = append(numbers, int64(f.Held))
		}
	}
	if s := r.Statement; s != nil {
		numbers = append(numbers, s.AppliedAt)
	}
	if c := r.C9Refused; c != nil {
		numbers = append(numbers, int64(c.Fields), int64(c.Statements), int64(c.KeyRotations))
	}
	return numbers
}

// isStage reports whether a value is one of the progress stages of observed state, the stages seams.Stage names.
func isStage(value string) bool {
	return slices.Contains([]string{
		"received", "building", "installing", "starting", "testing", "live", "failed",
	}, value)
}

func (p *PolicySummary) valid() bool {
	return p == nil || (digestPattern.MatchString(p.Digest) && p.Sequence >= 1 && p.Sequence <= maxSequence &&
		(p.BreakGlass == nil || digestPattern.MatchString(p.BreakGlass.Digest)))
}

func (b *BuildState) valid() bool {
	return b == nil || (isBuildState(b.State) && digestPattern.MatchString(b.ReleaseDigest) && isOptionalCode(b.Code))
}

func (o ObservedState) chainNumbers() []int64 {
	var numbers []int64
	if p := o.TrustPolicy; p != nil {
		c := p.Counts
		numbers = append(numbers, int64(c.Keys), int64(c.People), int64(c.CIIdentities), int64(c.ReachPeople),
			int64(c.ReachDomains), int64(c.ReachSystems))
		if g := p.BreakGlass; g != nil {
			numbers = append(numbers, g.At, g.BlockedUntil, int64(g.Warned))
		}
	}
	if b := o.Builder; b != nil {
		numbers = append(numbers, int64(b.BuildsRun), int64(b.BuildsFailed), int64(b.RefusedSandboxMissing),
			int64(b.QueueWaitSeconds))
	}
	if l := o.VerifiedWhenLive; l != nil {
		numbers = append(numbers, int64(l.CaseTests.Passed), int64(l.CaseTests.Failed), int64(l.Attacks.Held),
			int64(l.Attacks.Failed), l.At)
	}
	return numbers
}

func isBuildState(value string) bool {
	switch value {
	case BuildQueued, BuildBuilding, BuildBuilt, BuildFailed:
		return true
	default:
		return false
	}
}

func isOptionalCode(value string) bool {
	return value == "" || codePattern.MatchString(value)
}

func isHealth(value string) bool {
	switch value {
	case "", HealthOK, HealthStale, HealthUnknown:
		return true
	default:
		return false
	}
}

// ReadObserved decodes a report and refuses one carrying a field the schema does not name, so no extra field travels.
func ReadObserved(raw []byte) (ObservedState, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var state ObservedState
	if err := decoder.Decode(&state); err != nil {
		return ObservedState{}, ErrRefused
	}
	if err := state.Valid(); err != nil {
		return ObservedState{}, err
	}
	return state, nil
}

// Call is one state-changing call to Egret: its idempotency key, the contract version, and the body. A duplicate
// carries the same idempotency key so Egret applies it once.
type Call struct {
	IdempotencyKey  string
	ContractVersion string
	Body            []byte
}

// Valid refuses a call with no idempotency key, a contract version that is not this one, or a body over the size limit.
func (c Call) Valid() error {
	if c.IdempotencyKey == "" || c.ContractVersion != ContractVersion || len(c.Body) > MaxBody {
		return ErrRefused
	}
	return nil
}

// VerifyStatement checks a signed Egret statement: its signature under the statement key in force, or under a key a
// rotation replaced when the statement was issued before that rotation (a statement issued later under a retired key
// is refused with the dsse code); then the closed statement shape (document-shape), then its window, refused with
// statement-expired. Nothing reads the payload before the signature passes. Its audit checkpoint is checked against
// the last recorded by the caller.
func VerifyStatement(pinned Pinned, raw string, now time.Time) (Verified, EgretStatement, error) {
	return verifyStatement(pinned, nil, raw, now)
}

// VerifyStatementFor is VerifyStatement that also checks who the statement is for: after its signature and shape, and
// before its window, the audience it names must be for expected: always this server's name, and its project once
// expected names one (a trust policy in force does). A statement for another server, or for another project once
// there is one, is refused with statement-audience-mismatch. An expected audience with no server is not set, so it
// fails closed: every statement is refused.
func VerifyStatementFor(pinned Pinned, expected StatementAudience, raw string, now time.Time) (Verified,
	EgretStatement, error,
) {
	return verifyStatement(pinned, &expected, raw, now)
}

func verifyStatement(pinned Pinned, expected *StatementAudience, raw string, now time.Time) (Verified,
	EgretStatement, error,
) {
	verified, err := verifyShape(pinned.keys, dsse.PayloadTypeC9EgretStatement, raw, nil, now)
	if err != nil {
		verified, err = pinned.verifyRetired(raw, now, err)
	}
	if err != nil {
		return Verified{}, EgretStatement{}, err
	}
	statement, err := ReadEgretStatement(verified.Payload)
	if err != nil {
		return Verified{}, EgretStatement{}, ErrShape
	}
	if expected != nil && !expected.Names(statement.Audience) {
		return Verified{}, EgretStatement{}, ErrStatementAudience
	}
	if verified.Fresh.Within(now, LifetimeOf(dsse.PayloadTypeC9EgretStatement)) != nil {
		return Verified{}, EgretStatement{}, ErrStatementExpired
	}
	return verified, statement, nil
}

// verifyRetired verifies a statement under each retired key whose rotation came after the statement was issued. With
// none, the first refusal stands.
func (p Pinned) verifyRetired(raw string, now time.Time, first error) (Verified, error) {
	for _, old := range p.retired {
		verified, err := verifyShape(old.keys, dsse.PayloadTypeC9EgretStatement, raw, nil, now)
		if err != nil {
			continue
		}
		if issued, ok := readUTC(verified.Fresh.IssuedAt); ok && issued.Before(old.until) {
			return verified, nil
		}
	}
	return Verified{}, first
}
