package egret

import (
	"bytes"
	"encoding/json"
	"regexp"
	"slices"
)

// codePattern is the fixed shape every observed-state code, identifier and version must match: letters, digits and a
// few joiners alone, so no field can carry a space, a free sentence or a customer's content name.
var codePattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,64}$`)

// digestPattern is the digest a writer writes: sha256 and 64 lowercase hex digits, $defs.digest of common.json.
var digestPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// environmentPattern is an environment name of the observed-state blocks, at most 64 characters.
var environmentPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// maxSequence is the largest trust policy sequence observed-state 1.1.0 allows, the largest integer JSON keeps exact.
const maxSequence = 1<<53 - 1

// ContractVersion is the version of the connector-link contract every state-changing call names.
const ContractVersion = "1"

// MaxBody is the largest body the connector sends or accepts, so a run-away document is refused.
const MaxBody = 1 << 16

// ObservedState is what the connector reports per environment: the running release, a health code, versions, resource
// numbers, counts of runs, approvals asked and answered, and guard blocks, the refusal counts, the last refusal, when
// Egret last saw it, and the contract version. Every field is a code, a number, an identifier or a time; a failure is
// a code, never text. No name of content and no payload leaves the server. Its freshness is set when the connector
// signs the sync call that carries it. Since observed-state 1.1.0 it also carries the trust policy in force as counts
// alone, the last source build, the builder counters and the result of the checks re-run from the built image, each
// optional and left out when the connector has none. It is the observed-state.json shape.
type ObservedState struct {
	Environment       string       `json:"environment"`
	Release           string       `json:"release"`
	Health            string       `json:"health"`
	ConfigVersion     string       `json:"config_version"`
	PolicyVersion     string       `json:"policy_version"`
	CPUMillis         int          `json:"cpu_millis"`
	MemoryMegabytes   int          `json:"memory_megabytes"`
	Runs              int          `json:"runs"`
	ApprovalsAsked    int          `json:"approvals_asked"`
	ApprovalsAnswered int          `json:"approvals_answered"`
	GuardBlocks       int          `json:"guard_blocks"`
	Failure           string       `json:"failure,omitempty"`
	At                int64        `json:"at"`
	Refusals          Refusals     `json:"refusals"`
	LastRefusal       *LastRefusal `json:"last_refusal,omitempty"`
	LastSeen          int64        `json:"last_seen"`
	Freshness
	ContractVersion  string         `json:"contract_version"`
	TrustPolicy      *PolicySummary `json:"trust_policy,omitempty"`
	Build            *BuildState    `json:"build,omitempty"`
	Builder          *BuilderCounts `json:"builder,omitempty"`
	VerifiedWhenLive *LiveResult    `json:"verified_when_live,omitempty"`
	RoadBlocks
}

// RoadBlocks are the observed-state blocks of the runtime road, filled only through seams.ObservedSources: the plan
// limits, the key removals waiting to be final, the failed-try counts, the AI marks, the guard's test environment
// counts, the progress of each release, the last Egret statement and the C9 refusals. Each holds counts, closed codes
// and opaque ids alone, never an email, a number or a name, and is left out when the server has none.
type RoadBlocks struct {
	Limits          *ObservedLimits    `json:"limits,omitempty"`
	RemovalsPending *ObservedRemovals  `json:"removals_pending,omitempty"`
	FixIt           []ObservedFixIt    `json:"fix_it,omitempty"`
	AIMark          []ObservedAIMark   `json:"ai_mark,omitempty"`
	TestEnvs        []ObservedTestEnv  `json:"test_envs,omitempty"`
	Progress        []ObservedProgress `json:"progress,omitempty"`
	Statement       *ObservedStatement `json:"statement,omitempty"`
	C9Refused       *ObservedC9Refused `json:"c9_refused,omitempty"`
}

// ObservedLimits is the plan limit on environments and how many the policy in force holds.
type ObservedLimits struct {
	MaxEnvironments int `json:"max_environments"`
	Environments    int `json:"environments"`
}

// ObservedRemovals is how many key removals wait to be final and the earliest time one is, in Unix seconds.
type ObservedRemovals struct {
	Count           int   `json:"count"`
	EarliestFinalAt int64 `json:"earliest_final_at"`
}

// ObservedFixIt is the failed-try count of one non-production environment.
type ObservedFixIt struct {
	Environment string `json:"environment"`
	FailedTries int    `json:"failed_tries"`
}

// ObservedAIMark is how many releases of one environment the AI made since the last person-signed one.
type ObservedAIMark struct {
	Environment  string `json:"environment"`
	ReleasesByAI int    `json:"releases_by_ai"`
}

// The states of a test environment's run ceiling and the code of a held first contact.
const (
	TestEnvOK          = "ok"
	TestEnvWarning     = "warning"
	TestEnvPaused      = "paused"
	FirstContactHeld   = "first-contact-held"
	maxFirstContacts   = 256
	maxEnvironmentRows = 51
	maxRunCeiling      = 1000
)

// ObservedTestEnv is the guard's counts of one test environment: messages held today, runs today against the
// ceiling, the ceiling state and the first messages held per new connection.
type ObservedTestEnv struct {
	Environment  string                 `json:"environment"`
	HeldToday    int                    `json:"held_today"`
	RunsToday    int                    `json:"runs_today"`
	Ceiling      int                    `json:"ceiling"`
	State        string                 `json:"state"`
	FirstContact []ObservedFirstContact `json:"first_contact"`
}

// MarshalJSON writes first_contact as an empty list rather than null, since the schema requires the list.
func (t ObservedTestEnv) MarshalJSON() ([]byte, error) {
	type plain ObservedTestEnv
	if t.FirstContact == nil {
		t.FirstContact = []ObservedFirstContact{}
	}
	return json.Marshal(plain(t))
}

// ObservedFirstContact is how many first messages of one new connection the guard holds, by opaque connection id.
type ObservedFirstContact struct {
	Connection string `json:"connection"`
	Held       int    `json:"held"`
	Code       string `json:"code"`
}

// ObservedProgress is the stage of one release on the runtime road.
type ObservedProgress struct {
	Environment   string `json:"environment"`
	ReleaseDigest string `json:"release_digest"`
	Stage         string `json:"stage"`
}

// ObservedStatement is the last Egret statement the server recorded: its audit checkpoint sequence, its digest and
// when it was applied, in Unix seconds.
type ObservedStatement struct {
	Sequence  int64  `json:"sequence"`
	Digest    string `json:"digest"`
	AppliedAt int64  `json:"applied_at"`
}

// ObservedC9Refused counts what the trimmed C9 refused: replies carrying a removed field, statements and key
// rotations.
type ObservedC9Refused struct {
	Fields       int `json:"fields"`
	Statements   int `json:"statements"`
	KeyRotations int `json:"key_rotations"`
}

// Refusals counts what the connector refused, by class: a document that did not read or was out of its window or on
// another contract version, a signature no pinned key made, an action off the list or an image refused, and a replay
// or older document. Since observed-state 1.1.0 it also counts releases the release gate refused, desired states or
// trust policies the policy check refused, and production approval statements refused; a zero count of those three
// is left out.
type Refusals struct {
	Document  int `json:"document"`
	Signature int `json:"signature"`
	Action    int `json:"action"`
	Replay    int `json:"replay"`
	Release   int `json:"release,omitempty"`
	Policy    int `json:"policy,omitempty"`
	Approval  int `json:"approval,omitempty"`
}

// PolicySummary is the trust policy in force on this server as observed state reports it: the digest of its exact
// payload bytes, its sequence and how many entries each list holds. It carries integers alone, never a key, a person,
// an address, a domain or a host. It is $defs/trustPolicy of observed-state 1.1.0. Since 1.2.0 it also says whether
// the policy in force is past its expires_at by the server's clock, which holds production, and carries the last
// break glass; each is left out when false or when break glass never ran.
type PolicySummary struct {
	Digest     string             `json:"digest"`
	Sequence   int64              `json:"sequence"`
	Counts     PolicyCounts       `json:"counts"`
	Expired    bool               `json:"expired,omitempty"`
	BreakGlass *BreakGlassWarning `json:"break_glass,omitempty"`
}

// BreakGlassWarning is the last break glass on this server, so Egret and the band warn every device of the policy it
// replaced: when it ran and until when production is refused, as Unix seconds, the digest of the policy it installed
// and how many devices of the old policy no longer sign. It holds no key, label or person. It is
// $defs/trustPolicy.break_glass of observed-state 1.2.0.
type BreakGlassWarning struct {
	At           int64  `json:"at"`
	Digest       string `json:"digest"`
	BlockedUntil int64  `json:"blocked_until"`
	Warned       int    `json:"warned"`
}

// PolicyCounts are how many keys, people, CI identities and reach entries of each kind the trust policy holds.
type PolicyCounts struct {
	Keys         int `json:"keys"`
	People       int `json:"people"`
	CIIdentities int `json:"ci_identities"`
	ReachPeople  int `json:"reach_people"`
	ReachDomains int `json:"reach_domains"`
	ReachSystems int `json:"reach_systems"`
}

// The states of the last source build on this server, $defs/build.state of observed-state 1.1.0.
const (
	BuildQueued   = "queued"
	BuildBuilding = "building"
	BuildBuilt    = "built"
	BuildFailed   = "failed"
)

// BuildState is the last source build on this server: its state, the digest of the release it builds and, when it
// failed, the builder code. It is $defs/build of observed-state 1.1.0.
type BuildState struct {
	State         string `json:"state"`
	ReleaseDigest string `json:"release_digest"`
	Code          string `json:"code,omitempty"`
}

// BuilderCounts are the server builder's counters since the connector started: builds run, builds failed, builds
// refused because the sandbox runtime is missing, and the seconds builds waited in the queue. It is $defs/builder of
// observed-state 1.1.0.
type BuilderCounts struct {
	BuildsRun             int `json:"builds_run"`
	BuildsFailed          int `json:"builds_failed"`
	RefusedSandboxMissing int `json:"refused_sandbox_missing"`
	QueueWaitSeconds      int `json:"queue_wait_seconds"`
}

// LiveResult is the re-run of the made-up case copies and the attack fixtures from the built image, with no network:
// the release it ran for, counts alone and when it finished, in seconds since the epoch. The real case is never on the
// server. It is $defs/verifiedWhenLive of observed-state 1.1.0.
type LiveResult struct {
	ReleaseDigest string         `json:"release_digest"`
	CaseTests     CaseTestCounts `json:"case_tests"`
	Attacks       AttackCounts   `json:"attacks"`
	At            int64          `json:"at"`
}

// CaseTestCounts are how many frozen case tests passed and failed when re-run from the built image.
type CaseTestCounts struct {
	Passed int `json:"passed"`
	Failed int `json:"failed"`
}

// AttackCounts are how many attack fixtures the guard held and how many got through when re-run from the built image.
type AttackCounts struct {
	Held   int `json:"held"`
	Failed int `json:"failed"`
}

// LastRefusal is the latest refusal: its reason code, the correlation id the local log carries, and when it happened,
// so a refused sync is told apart from a stalled one.
type LastRefusal struct {
	Code          string `json:"code"`
	CorrelationID string `json:"correlation_id"`
	At            int64  `json:"at"`
}

// Valid refuses an observed state unless every field matches its fixed shape: the environment, release, versions and
// company state are codes, the health is one of the closed codes, the failure is an optional code, the numbers are not
// negative and the time is not before the epoch. A value that does not match is refused, so no field carries free text
// or a customer's content name.
func (o ObservedState) Valid() error {
	if !isHealth(o.Health) {
		return ErrRefused
	}
	codes := []string{o.Environment, o.Release, o.ConfigVersion, o.PolicyVersion, o.Failure}
	if o.LastRefusal != nil {
		codes = append(codes, o.LastRefusal.Code, o.LastRefusal.CorrelationID)
	}
	for _, field := range codes {
		if !isOptionalCode(field) {
			return ErrRefused
		}
	}
	if o.negativeNumber() || o.At < 0 || o.LastSeen < 0 {
		return ErrRefused
	}
	if o.ContractVersion != "" && o.ContractVersion != ContractVersion {
		return ErrRefused
	}
	return o.validChain()
}

func (o ObservedState) negativeNumber() bool {
	numbers := []int{
		o.CPUMillis, o.MemoryMegabytes, o.Runs, o.ApprovalsAsked, o.ApprovalsAnswered, o.GuardBlocks,
		o.Refusals.Document, o.Refusals.Signature, o.Refusals.Action, o.Refusals.Replay,
		o.Refusals.Release, o.Refusals.Policy, o.Refusals.Approval,
	}
	for _, n := range numbers {
		if n < 0 {
			return true
		}
	}
	return false
}

// validChain refuses an observed-state 1.1.0 part out of its shape: a digest a writer would not write, a policy
// sequence outside 1 to 2^53-1, a build state off the closed set, a build code that is not a code, or a negative
// count or time.
func (o ObservedState) validChain() error {
	if !o.TrustPolicy.valid() || !o.Build.valid() {
		return ErrRefused
	}
	if l := o.VerifiedWhenLive; l != nil && !digestPattern.MatchString(l.ReleaseDigest) {
		return ErrRefused
	}
	for _, n := range o.chainNumbers() {
		if n < 0 {
			return ErrRefused
		}
	}
	if !o.validRoad() {
		return ErrRefused
	}
	return nil
}

// validRoad refuses a runtime road block out of its shape: a negative count or time, an environment that is not a name,
// a digest a writer would not write, a stage or ceiling state off its closed set, a ceiling over 1000, a statement
// sequence outside 1 to 2^53-1, a first contact that is not an opaque id with its code, or a list over its limit.
func (r RoadBlocks) validRoad() bool {
	rows := []int{len(r.FixIt), len(r.AIMark), len(r.TestEnvs), len(r.Progress)}
	if slices.Max(rows) > maxEnvironmentRows {
		return false
	}
	if s := r.Statement; s != nil &&
		(s.Sequence < 1 || s.Sequence > maxSequence || !digestPattern.MatchString(s.Digest)) {
		return false
	}
	return r.validRows() && r.namedRows() && !slices.ContainsFunc(r.numbers(), func(n int64) bool { return n < 0 })
}

// validRows refuses a progress row or a test environment out of its shape.
func (r RoadBlocks) validRows() bool {
	badProgress := slices.ContainsFunc(r.Progress, func(p ObservedProgress) bool {
		return !environmentPattern.MatchString(p.Environment) || !digestPattern.MatchString(p.ReleaseDigest) ||
			!isStage(p.Stage)
	})
	return !badProgress && !slices.ContainsFunc(r.TestEnvs, func(t ObservedTestEnv) bool { return !t.valid() })
}

func (r RoadBlocks) namedRows() bool {
	names := make([]string, 0, len(r.FixIt)+len(r.AIMark))
	for _, f := range r.FixIt {
		names = append(names, f.Environment)
	}
	for _, a := range r.AIMark {
		names = append(names, a.Environment)
	}
	return !slices.ContainsFunc(names, func(name string) bool { return !environmentPattern.MatchString(name) })
}

func (t ObservedTestEnv) valid() bool {
	if !environmentPattern.MatchString(t.Environment) || t.Ceiling > maxRunCeiling ||
		len(t.FirstContact) > maxFirstContacts {
		return false
	}
	switch t.State {
	case TestEnvOK, TestEnvWarning, TestEnvPaused:
	default:
		return false
	}
	return !slices.ContainsFunc(t.FirstContact, func(f ObservedFirstContact) bool {
		return !codePattern.MatchString(f.Connection) || f.Code != FirstContactHeld
	})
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
	for _, a := range r.AIMark {
		numbers = append(numbers, int64(a.ReleasesByAI))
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
