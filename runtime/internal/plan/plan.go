// Package plan decodes the compiled plan of one agent into Go structs that mirror
// packages/contract/src/types.ts field for field.
package plan

import "encoding/json"

// Version is the only plan format this guard reads.
const Version = 1

// Plan is the compiled plan of one agent: what the runtime runs.
type Plan struct {
	Plan        int             `json:"plan"`
	Agent       string          `json:"agent"`
	Namespace   string          `json:"namespace,omitempty"`
	Module      string          `json:"module,omitempty"`
	Version     string          `json:"version"`
	Title       string          `json:"title,omitempty"`
	Input       json.RawMessage `json:"input,omitempty"`
	Output      json.RawMessage `json:"output,omitempty"`
	OutputReads []string        `json:"outputReads,omitempty"`
	Budget      *Budget         `json:"budget,omitempty"`
	// ParkThreshold is how many seconds a wait may last inside one invocation before it parks; 0 takes the default.
	ParkThreshold int `json:"parkThreshold,omitempty"`
	// Profile is the time profile of baori.config.ts, such as test-fast; empty for normal time.
	Profile string `json:"profile,omitempty"`
	// RunFolderDays is how many days a run's working files are kept after it is resolved; 0 takes 14.
	RunFolderDays int `json:"runFolderDays,omitempty"`
	// ModelCallback is how long a model step parked on a callback waits; 0 takes the default.
	ModelCallback Duration `json:"modelCallback,omitzero"`
	Risk          string   `json:"risk,omitempty"`
	// CaptureContent lets the run's content leave in trace spans and in run.started; off when absent.
	CaptureContent bool            `json:"captureContent,omitempty"`
	Manifest       json.RawMessage `json:"manifest,omitempty"`
	Connections    []string        `json:"connections,omitempty"`
	Memory         []string        `json:"memory,omitempty"`
	Knowledge      []string        `json:"knowledge,omitempty"`
	Steps          []Step          `json:"steps"`
	OnFailed       *FailureAction  `json:"onFailed,omitempty"`
	Metadata       json.RawMessage `json:"metadata,omitempty"`
}

// Started is the run input run.started keeps: the input itself only when the agent captures content.
func (p *Plan) Started(input any) any {
	if p == nil || !p.CaptureContent {
		return nil
	}
	return input
}
