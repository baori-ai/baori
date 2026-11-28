// Package wire holds the messages of the worker protocol, so the engine can speak them without knowing the transport.
package wire

import (
	"errors"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
)

// ErrNoAnswer means no usable answer came back: a write that gets this may have reached the provider.
var ErrNoAnswer = errors.New("no usable answer")

// ErrUnreachable means the worker could not be reached at all. It always comes together with ErrNoAnswer.
var ErrUnreachable = errors.New("the worker did not answer")

// CallError is the error a worker answers with.
type CallError struct {
	Message   string `json:"message"`
	Retryable bool   `json:"retryable"`
}

// Error gives the worker's sentence.
func (e *CallError) Error() string {
	return e.Message
}

// Retryable tells whether another try may help: the worker said so, or it gave no usable answer.
func Retryable(err error) bool {
	if errors.Is(err, ErrNoAnswer) {
		return true
	}
	var call *CallError
	return errors.As(err, &call) && call.Retryable
}

// Map parts of a memory or knowledge line: what its .about, .with or .for reads. Other steps have one mapping and
// send no part.
const (
	PartAbout = "about"
	PartWith  = "with"
	PartFor   = "for"
)

// MapRequest asks for a step's input, or for one part of a memory or knowledge line.
type MapRequest struct {
	Agent   string         `json:"agent"`
	Path    string         `json:"path"`
	Part    string         `json:"part,omitempty"`
	Context map[string]any `json:"context"`
	Held    *HeldContext   `json:"held,omitempty"`
}

// MapResponse is a step's input and what the mapping read.
type MapResponse struct {
	Input        any      `json:"input,omitempty"`
	Reads        []string `json:"reads,omitempty"`
	ReadsPartial bool     `json:"readsPartial,omitempty"`
}

// ExecuteRequest runs a tool, code or notification body.
type ExecuteRequest struct {
	Agent       string         `json:"agent"`
	Path        string         `json:"path"`
	Input       any            `json:"input,omitempty"`
	Context     map[string]any `json:"context"`
	Held        *HeldContext   `json:"held,omitempty"`
	Attempt     int            `json:"attempt"`
	OperationID string         `json:"operationId,omitempty"`
	Person      string         `json:"person,omitempty"`
	Ticket      *Ticket        `json:"ticket,omitempty"`
}

// Ticket is where the outside job of a slow tool posts its answer, and until when the address is open.
type Ticket struct {
	URL      string    `json:"url"`
	Deadline time.Time `json:"deadline"`
}

// ExecuteResponse is what the body returned. Source is where the answer of a connector tool on fakes came from.
type ExecuteResponse struct {
	Output    any          `json:"output,omitempty"`
	Untrusted bool         `json:"untrusted,omitempty"`
	Preview   string       `json:"preview,omitempty"`
	Cost      *events.Cost `json:"cost,omitempty"`
	Source    string       `json:"source,omitempty"`
	// Parked says a slow tool started its outside job and returned nothing: the run waits for its ticket.
	Parked bool `json:"parked,omitempty"`
}

// ConditionRequest evaluates a gate, approval or step condition.
type ConditionRequest struct {
	Agent   string         `json:"agent"`
	Path    string         `json:"path"`
	Context map[string]any `json:"context"`
	Held    *HeldContext   `json:"held,omitempty"`
}

// ConditionResponse is the condition's value. The client turns an answer with no boolean result into an error.
type ConditionResponse struct {
	Result bool `json:"result"`
}

// OutputRequest asks for an agent's output; the path is the sub-agent's step, or empty for the top agent.
type OutputRequest struct {
	Agent   string         `json:"agent"`
	Path    string         `json:"path"`
	Context map[string]any `json:"context"`
	Held    *HeldContext   `json:"held,omitempty"`
}

// OutputResponse is the agent's output.
type OutputResponse struct {
	Output any `json:"output,omitempty"`
}

// FakeRequest asks for an AI step's faked answer.
type FakeRequest struct {
	Agent string `json:"agent"`
	Path  string `json:"path"`
	Step  string `json:"step"`
	Input any    `json:"input,omitempty"`
}

// FakeResponse is the faked answer and what it would have cost.
type FakeResponse struct {
	Output any          `json:"output,omitempty"`
	Cost   *events.Cost `json:"cost,omitempty"`
}

// ReportRequest tells the worker what a memory or search line did in a fakes, replay or test run, so a test can
// assert on it: the memory or set by its plan name, the verb, the subject id, the fields recalled or written and the
// question searched for. A live run never reports.
type ReportRequest struct {
	Agent    string `json:"agent"`
	Path     string `json:"path"`
	Memory   string `json:"memory,omitempty"`
	Set      string `json:"set,omitempty"`
	Verb     string `json:"verb"`
	Subject  any    `json:"subject,omitempty"`
	Fields   any    `json:"fields,omitempty"`
	Question any    `json:"question,omitempty"`
	Passages int    `json:"passages,omitempty"`
}

// ReportResponse is the worker's empty acknowledgement of a report.
type ReportResponse struct{}

// CheckRequest asks a slow tool's check whether the outside job its ticket names finished.
type CheckRequest struct {
	Agent  string  `json:"agent"`
	Path   string  `json:"path"`
	Input  any     `json:"input"`
	Ticket *Ticket `json:"ticket"`
}

// CheckResponse is what the check found: the answer when the job finished, nothing when it is not ready.
type CheckResponse struct {
	Ready  bool `json:"ready"`
	Output any  `json:"output,omitempty"`
}

// ReconcileRequest asks a tool what happened to an operation.
type ReconcileRequest struct {
	Agent       string `json:"agent"`
	Path        string `json:"path"`
	OperationID string `json:"operationId"`
}

// ReconcileResponse is what the tool found out.
type ReconcileResponse struct {
	Outcome string `json:"outcome"`
	Output  any    `json:"output,omitempty"`
}
