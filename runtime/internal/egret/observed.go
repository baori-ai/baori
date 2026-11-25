package egret

import (
	"bytes"
	"encoding/json"
	"regexp"
)

// codePattern is the fixed shape every observed-state code, identifier and version must match: letters, digits and a
// few joiners alone, so no field can carry a space, a free sentence or a customer's content name.
var codePattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,64}$`)

// ContractVersion is the version of the connector-link contract every state-changing call names.
const ContractVersion = "1"

// MaxBody is the largest body the connector sends or accepts, so a run-away document is refused.
const MaxBody = 1 << 16

// ObservedState is what the connector reports per environment: the running release, a health code, versions, resource
// numbers, counts of runs, approvals asked and answered, and guard blocks, the refusal counts, the last refusal, when
// Egret last saw it, and the contract version. Every field is a code, a number, an identifier or a time; a failure is
// a code, never text. No name of content and no payload leaves the server. Its freshness is set when the connector
// signs the sync call that carries it. It is the observed-state.json shape.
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
	ContractVersion string `json:"contract_version"`
}

// Refusals counts what the connector refused, by class: a document that did not read or was out of its window or on
// another contract version, a signature no pinned key made, an action off the list or an image refused, and a replay
// or older document.
type Refusals struct {
	Document  int `json:"document"`
	Signature int `json:"signature"`
	Action    int `json:"action"`
	Replay    int `json:"replay"`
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
	return nil
}

func (o ObservedState) negativeNumber() bool {
	numbers := []int{
		o.CPUMillis, o.MemoryMegabytes, o.Runs, o.ApprovalsAsked, o.ApprovalsAnswered, o.GuardBlocks,
		o.Refusals.Document, o.Refusals.Signature, o.Refusals.Action, o.Refusals.Replay,
	}
	for _, n := range numbers {
		if n < 0 {
			return true
		}
	}
	return false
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
