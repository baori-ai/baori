// Package asks holds the shapes of the Egret asks blocks: the refused releases and approvals a report lists, the audit
// confirmation it answers with, and the audit batch a sync reply delivers. It checks each block's own shape; package
// egret aliases these types and checks them as part of observed state.
package asks

import (
	"encoding/json"
	"regexp"
	"slices"
)

// The bounds of the Egret asks blocks: the refused releases kept, newest first, the approvals reported, and the roles
// one approval asks; sync-reply audit batches carry this contract version and at most MaxAuditEvents events. MaxTime
// is the largest time or sequence JSON keeps exact.
const (
	MaxRefusedReleases = 32
	MaxApprovalDetails = 64
	maxAskedRoles      = 16
	AuditBatchVersion  = "egret.audit.batch.v1"
	MaxAuditEvents     = 500
	MaxTime            = 1<<53 - 1
)

// The Egret asks patterns: a release digest, sha256 and 64 lowercase hex digits; an environment name of at most 64
// characters; a lowercase code of at most 64 characters, which is how a refusal code, an agent name and an
// approver role are all written, so no person's name or address passes as a role; a company ULID in either case, as
// Egret writes it lowercase and a reader compares ULIDs case-insensitively; Egret's audit event hash, 64 lowercase hex
// digits; and a base64url signature without padding.
var (
	digestPattern      = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	environmentPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	codePattern        = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)
	ulidPattern        = regexp.MustCompile(`^[0-7][0-9A-HJKMNP-TV-Za-hjkmnp-tv-z]{25}$`)
	auditHashPattern   = regexp.MustCompile(`^[0-9a-f]{64}$`)
	signaturePattern   = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
)

// Report are the Egret asks blocks observed state carries and a sync call's report mirrors, sync-call.json
// $defs.report, each left out when empty.
type Report struct {
	RefusedReleases       []RefusedRelease   `json:"refused_releases,omitempty"`
	Approvals             []ApprovalDetail   `json:"approvals,omitempty"`
	AuditConfirmation     *AuditConfirmation `json:"audit_confirmation,omitempty"`
	AsleepAt              int64              `json:"asleep_at,omitempty"`
	SettingsSchemaVersion int                `json:"settings_schema_version,omitempty"`
}

// Shaped refuses an asks block out of its shape: a list past its max, a refused release or approval off its patterns
// or closed sets, an audit confirmation that is neither a whole confirmation nor a known refusal, or a time or version
// out of range.
func (r Report) Shaped() bool {
	if len(r.RefusedReleases) > MaxRefusedReleases || len(r.Approvals) > MaxApprovalDetails ||
		!ValidTime(r.AsleepAt) || r.SettingsSchemaVersion < 0 {
		return false
	}
	badRelease := slices.ContainsFunc(r.RefusedReleases, func(r RefusedRelease) bool {
		return !digestPattern.MatchString(r.Release) || !environmentPattern.MatchString(r.Environment) ||
			!ValidCode(r.Code) || !ValidTime(r.At)
	})
	return !badRelease && !slices.ContainsFunc(r.Approvals, func(a ApprovalDetail) bool { return !a.Valid() }) &&
		r.AuditConfirmation.Valid()
}

// RefusedRelease is one release the road refused: its digest, the environment, the refusal code and when, in Unix
// seconds. Observed state keeps the newest MaxRefusedReleases, newest first.
type RefusedRelease struct {
	Release     string `json:"release"`
	Environment string `json:"environment"`
	Code        string `json:"code"`
	At          int64  `json:"at"`
}

// ApprovalDetail is one approval the guard asked: the agent, its plan risk, the approver roles asked, when the answer
// is due in Unix seconds and its status. It names roles alone, never a person.
type ApprovalDetail struct {
	Agent      string   `json:"agent"`
	Risk       string   `json:"risk"`
	AskedRoles []string `json:"asked_roles"`
	DueAt      int64    `json:"due_at"`
	Status     string   `json:"status"`
}

// MarshalJSON writes asked_roles as an empty list rather than null, since the schema requires the list.
func (a ApprovalDetail) MarshalJSON() ([]byte, error) {
	type plain ApprovalDetail
	if a.AskedRoles == nil {
		a.AskedRoles = []string{}
	}
	return json.Marshal(plain(a))
}

// Valid refuses an approval off its patterns or closed sets, an asked role that is not a role code or a repeated role.
func (a ApprovalDetail) Valid() bool {
	if !ValidCode(a.Agent) || !ValidTime(a.DueAt) || len(a.AskedRoles) > maxAskedRoles ||
		!slices.Contains([]string{"low", "medium", "high"}, a.Risk) ||
		!slices.Contains([]string{"pending", "approved", "declined", "expired"}, a.Status) {
		return false
	}
	for i, role := range a.AskedRoles {
		if !ValidCode(role) || slices.Contains(a.AskedRoles[:i], role) {
			return false
		}
	}
	return true
}

// AuditConfirmation is the connector's answer to the last Egret audit batch: the last sequence and hash it holds with
// the enrolled key's signature over them, or the audit code it refused the batch with.
type AuditConfirmation struct {
	ContractVersion string `json:"contract_version"`
	Company         string `json:"company"`
	LastSequence    int64  `json:"last_sequence,omitempty"`
	LastHash        string `json:"last_hash,omitempty"`
	Signature       string `json:"signature,omitempty"`
	Refused         string `json:"refused,omitempty"`
}

// Valid takes no confirmation, a whole confirmation or a known refusal, and refuses anything else.
func (c *AuditConfirmation) Valid() bool {
	if c == nil {
		return true
	}
	if c.ContractVersion != AuditBatchVersion || !ulidPattern.MatchString(c.Company) {
		return false
	}
	if c.Refused != "" {
		return c.refusal()
	}
	return c.LastSequence >= 1 && c.LastSequence <= MaxTime && auditHashPattern.MatchString(c.LastHash) &&
		signaturePattern.MatchString(c.Signature)
}

// refusal takes a known refusal code with no sequence, hash or signature beside it.
func (c *AuditConfirmation) refusal() bool {
	return slices.Contains(AuditRefusalCodes(), c.Refused) && c.LastSequence == 0 && c.LastHash == "" &&
		c.Signature == ""
}

// AuditRefusalCodes are the codes a connector refuses an Egret audit batch with.
func AuditRefusalCodes() []string {
	return []string{
		"audit-contract-version", "audit-company", "audit-sequence-gap", "audit-sequence-overlap",
		"audit-chain-broken", "audit-hash-mismatch", "audit-batch-too-large",
	}
}

// AuditBatch is Egret's audit batch as its AuditBatch toArray writes it (egret.audit.batch.v1): why a batch is empty
// when it is (empty, needs_update or asleep), the company, the first and last sequence (null when empty), the settings
// version and at most MaxAuditEvents events. It is sync-reply.json audit.
type AuditBatch struct {
	ContractVersion string       `json:"contract_version"`
	Answer          string       `json:"answer"`
	Company         string       `json:"company"`
	FirstSequence   *int64       `json:"first_sequence"`
	LastSequence    *int64       `json:"last_sequence"`
	SettingsVersion int          `json:"settings_version"`
	Events          []AuditEvent `json:"events"`
}

// AuditEvent is one delivered audit event as Egret's TakeAuditBatch writes it: identifiers and codes only, the time
// exactly as hashed, its previous hash and its hash. A nullable field is a pointer or a nil list. It is sync-reply.json
// $defs/auditEvent.
type AuditEvent struct {
	ULID         string   `json:"ulid"`
	Sequence     int64    `json:"sequence"`
	RecordedAt   string   `json:"recorded_at"`
	Code         string   `json:"code"`
	ActorKind    string   `json:"actor_kind"`
	ActorID      *string  `json:"actor_id"`
	SubjectKind  string   `json:"subject_kind"`
	SubjectID    string   `json:"subject_id"`
	ObjectKind   *string  `json:"object_kind"`
	ObjectID     *string  `json:"object_id"`
	Reason       *string  `json:"reason"`
	Codes        []string `json:"codes"`
	PreviousHash string   `json:"previous_hash"`
	Hash         string   `json:"hash"`
}

// Bounded reports whether an audit batch is absent or an object of at most MaxAuditEvents events. Its chain and
// contract version are checked where the batch is taken, so a bad one is refused with its audit code, not dropped.
func Bounded(raw json.RawMessage) bool {
	if len(raw) == 0 {
		return true
	}
	var batch struct {
		Events []json.RawMessage `json:"events"`
	}
	return raw[0] == '{' && json.Unmarshal(raw, &batch) == nil && len(batch.Events) <= MaxAuditEvents
}

// ValidCode reports whether a refusal code, agent name or role is a lowercase code of at most 64 characters.
func ValidCode(code string) bool { return codePattern.MatchString(code) }

// ValidTime reports whether a time in Unix seconds is in range: not before the epoch and exact in JSON.
func ValidTime(at int64) bool { return at >= 0 && at <= MaxTime }
