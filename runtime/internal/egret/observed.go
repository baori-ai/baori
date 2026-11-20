package egret

import (
	"bytes"
	"encoding/json"
	"strings"
)

// ContractVersion is the version of the connector-link contract every state-changing call names.
const ContractVersion = "1"

// MaxBody is the largest body the connector sends or accepts, so a run-away document is refused.
const MaxBody = 1 << 16

// ObservedState is what the connector reports per environment: the running release, a health code, versions, resource
// numbers, and counts of runs, approvals asked and answered, and guard blocks. Every field is a code, a number, an
// identifier or a time; a failure is a code, never text. No name of content and no payload leaves the server.
type ObservedState struct {
	Environment       string `json:"environment"`
	Release           string `json:"release"`
	Health            string `json:"health"`
	ConfigVersion     string `json:"config_version"`
	PolicyVersion     string `json:"policy_version"`
	CPUMillis         int    `json:"cpu_millis"`
	MemoryMegabytes   int    `json:"memory_megabytes"`
	Runs              int    `json:"runs"`
	ApprovalsAsked    int    `json:"approvals_asked"`
	ApprovalsAnswered int    `json:"approvals_answered"`
	GuardBlocks       int    `json:"guard_blocks"`
	Failure           string `json:"failure,omitempty"`
	At                int64  `json:"at"`
}

// Valid refuses an observed state whose failure field carries anything but a short code: no space, so no free text and
// no name of content leaves the server.
func (o ObservedState) Valid() error {
	if strings.ContainsAny(o.Failure, " \t\n") || len(o.Failure) > 64 {
		return ErrRefused
	}
	return nil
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
