package delivery

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// Body is the posted shape, version 1: the run, how it ended and when, and its output, or, when the output is over
// OutputCap, no output and the run's own address to read it from with the same key.
type Body struct {
	Version       int             `json:"version"`
	RunID         string          `json:"runId"`
	Agent         string          `json:"agent"`
	Status        string          `json:"status"`
	Reason        string          `json:"reason,omitempty"`
	Disclosure    string          `json:"disclosure,omitempty"`
	EndedAt       time.Time       `json:"endedAt"`
	Output        json.RawMessage `json:"output,omitempty"`
	OutputOmitted bool            `json:"outputOmitted,omitempty"`
	OutputURL     string          `json:"outputUrl,omitempty"`
}

// RunPath is the guard address a caller reads a run from, the pointer a body carries in place of a large output.
func RunPath(runID string) string {
	return "/api/runs/" + runID
}

// BodyOf encodes the body of a run that ended at the time given. Every field of the body encodes, since the output
// is JSON it marshalled itself.
func BodyOf(run store.Run, ended time.Time) ([]byte, error) {
	body := Body{
		Version: BodyVersion, RunID: run.ID, Agent: run.Agent, Status: run.Status, Reason: run.Reason,
		EndedAt: ended.UTC(), Disclosure: run.Disclosure,
	}
	if run.Result != nil {
		output, err := json.Marshal(run.Result)
		if err != nil {
			return nil, fmt.Errorf("encoding the output of run %s: %w", run.ID, err)
		}
		body.Output = output
	}
	if len(body.Output) > OutputCap {
		body.Output, body.OutputOmitted, body.OutputURL = nil, true, RunPath(run.ID)
	}
	return json.Marshal(body)
}
