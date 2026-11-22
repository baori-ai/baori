package replay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/connections"
)

// ErrNotRecorded marks a tool call a replay has no recorded answer for. It is refused, never made live.
var ErrNotRecorded = errors.New("the case recorded no answer for this tool call, and a replay never calls a live tool")

// Answer is one tool answer a case recorded: the tool, on which connection, the input it was given and its output.
type Answer struct {
	Tool       string          `json:"tool"`
	Connection string          `json:"connection,omitempty"`
	Input      json.RawMessage `json:"input,omitempty"`
	Output     json.RawMessage `json:"output"`
}

// Recorded is the only tool caller a replay has: it answers each call from the case's recorded answers, in the
// order each tool was called, and refuses a call it holds no answer for.
type Recorded struct {
	mu      sync.Mutex
	answers []Answer
	used    []bool
	refused int
	served  int
}

// NewRecorded reads a case's recorded answers, a JSON list of Answer; an empty or null list answers nothing.
func NewRecorded(raw json.RawMessage) (*Recorded, error) {
	var answers []Answer
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &answers); err != nil {
			return nil, fmt.Errorf("reading the recorded tool answers of a case: %w", err)
		}
	}
	return &Recorded{answers: answers, used: make([]bool, len(answers))}, nil
}

// Call gives the first recorded answer of the tool not given yet, and refuses a call with none.
func (r *Recorded) Call(_ context.Context, tool connections.Tool, _ any) (any, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i, answer := range r.answers {
		if r.used[i] || answer.Tool != tool.Name || (answer.Connection != "" && answer.Connection != tool.Connection) {
			continue
		}
		r.used[i] = true
		r.served++
		var output any
		if err := json.Unmarshal(answer.Output, &output); err != nil {
			return nil, fmt.Errorf("reading the recorded answer of %s: %w", tool.Name, err)
		}
		return output, nil
	}
	r.refused++
	return nil, fmt.Errorf("%w: %s/%s", ErrNotRecorded, tool.Connection, tool.Name)
}

// Counts gives how many calls were answered from the records and how many were refused.
func (r *Recorded) Counts() (served, refused int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.served, r.refused
}
