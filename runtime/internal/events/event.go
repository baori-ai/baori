// Package events holds the event shape of packages/contract/schema/events.json and the hub that wakes up readers.
package events

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/plan"
)

// Event is one line of a run's stream: the AG-UI common fields, then the fields each type adds.
type Event struct {
	Type      string `json:"type"`
	Timestamp Stamp  `json:"timestamp"`
	RunID     string `json:"runId"`
	ThreadID  string `json:"threadId,omitempty"`
	Seq       int    `json:"seq,omitempty"`
	Trace     *Trace `json:"trace,omitempty"`

	StepName     string   `json:"stepName,omitempty"`
	Step         *StepRef `json:"step,omitempty"`
	Status       string   `json:"status,omitempty"`
	Input        any      `json:"input,omitempty"`
	Reads        []string `json:"reads,omitempty"`
	ReadsPartial bool     `json:"readsPartial,omitempty"`
	Output       any      `json:"output,omitempty"`
	Error        string   `json:"error,omitempty"`
	DurationMs   Millis   `json:"durationMs,omitempty"`
	Cost         *Cost    `json:"cost,omitempty"`
	Untrusted    bool     `json:"untrusted,omitempty"`
	// Disclosure is the sentence RUN_STARTED carries for the app that shows the run to a person.
	Disclosure string `json:"disclosure,omitempty"`

	ToolCallID   string `json:"toolCallId,omitempty"`
	ToolCallName string `json:"toolCallName,omitempty"`
	Service      string `json:"service,omitempty"`
	Access       string `json:"access,omitempty"`
	Delta        string `json:"delta,omitempty"`
	MessageID    string `json:"messageId,omitempty"`
	Content      string `json:"content,omitempty"`
	Role         string `json:"role,omitempty"`

	Outcome   string   `json:"outcome,omitempty"`
	Result    any      `json:"result,omitempty"`
	StoppedBy *StepRef `json:"stoppedBy,omitempty"`
	// Reason is why RUN_FINISHED says the run stopped, as the plan's orStop words it.
	Reason string `json:"reason,omitempty"`

	Agent   string `json:"agent,omitempty"`
	Version string `json:"version,omitempty"`
	Mode    string `json:"mode,omitempty"`
	Entry   string `json:"entry,omitempty"`
	Actor   *Actor `json:"actor,omitempty"`

	Message string `json:"message,omitempty"`
	Code    string `json:"code,omitempty"`

	Name  string         `json:"name,omitempty"`
	Value map[string]any `json:"value,omitempty"`
	By    string         `json:"by,omitempty"`
}

// The kinds of actor that can start a run.
const (
	ActorKey    = "api-key"
	ActorSystem = "system"
	ActorNone   = "none"
	ActorDev    = "dev"
	ActorUser   = "user"
	ActorClient = "client"
)

// Actor is who started a run, decided by the guard alone: a named key, the scheduler, no key, the dev key, a person
// signed in through a listed issuer, or an OAuth client carrying its person. A person's name is the issuer's
// configured name and the subject joined by #, never an email. It never holds a key or a token.
type Actor struct {
	Kind   string `json:"kind"`
	Name   string `json:"name,omitempty"`
	Client string `json:"client,omitempty"`
}

// OrNone gives the actor, or kind none when it is empty.
func (a Actor) OrNone() Actor {
	if a.Kind == "" {
		return Actor{Kind: ActorNone}
	}
	return a
}

// Person gives the name of an actor that is a person, a caller with a named key or a signed-in person, and nothing
// for any other kind.
func (a Actor) Person() string {
	if a.Kind != ActorKey && a.Kind != ActorUser && a.Kind != ActorClient {
		return ""
	}
	return a.Name
}

// Subject gives the key a person's own records are kept under, the kind and the name, so actors of two kinds with
// one name never share one; a client's person is kept as the user it carries. Nothing for an actor that is not a
// person.
func (a Actor) Subject() string {
	if a.Person() == "" {
		return ""
	}
	if a.Kind == ActorClient {
		return ActorUser + ":" + a.Name
	}
	return a.Kind + ":" + a.Name
}

// SubjectName gives the name a subject was made from, as the person is shown; any other text as it is.
func SubjectName(subject string) string {
	for _, kind := range []string{ActorKey, ActorUser} {
		if name, ok := strings.CutPrefix(subject, kind+":"); ok {
			return name
		}
	}
	return subject
}

// Trace is the W3C trace context of an event.
type Trace struct {
	TraceID      string `json:"traceId"`
	SpanID       string `json:"spanId"`
	ParentSpanID string `json:"parentSpanId,omitempty"`
}

// StepRef names a step in an event.
type StepRef struct {
	ID      string `json:"id"`
	Path    string `json:"path"`
	Kind    string `json:"kind"`
	Title   string `json:"title,omitempty"`
	Attempt int    `json:"attempt,omitempty"`
}

// Cost is what a step or a run cost.
type Cost struct {
	Money     *plan.Money `json:"money,omitempty"`
	TokensIn  int         `json:"tokensIn,omitempty"`
	TokensOut int         `json:"tokensOut,omitempty"`
	Cached    bool        `json:"cached,omitempty"`
	// CacheWriteTokens and CacheReadTokens are input tokens written to and read from the prompt cache, priced at their
	// own rates and not counted in TokensIn.
	CacheWriteTokens int `json:"cacheWriteTokens,omitempty"`
	CacheReadTokens  int `json:"cacheReadTokens,omitempty"`
}

// Custom builds a CUSTOM event; the engine stamps the rest.
func Custom(name string, value map[string]any) Event {
	return Event{Type: TypeCustom, Name: name, Value: value}
}

// Stamp is an instant that travels as milliseconds since the epoch, as AG-UI asks.
type Stamp struct {
	time.Time
}

// MarshalJSON writes the instant as an integer.
func (s Stamp) MarshalJSON() ([]byte, error) {
	return json.Marshal(s.UnixMilli())
}

// UnmarshalJSON reads an integer number of milliseconds.
func (s *Stamp) UnmarshalJSON(data []byte) error {
	var millis int64
	if err := json.Unmarshal(data, &millis); err != nil {
		return fmt.Errorf("a timestamp must be whole milliseconds: %w", err)
	}
	s.Time = time.UnixMilli(millis)
	return nil
}

// Millis is a duration that travels as whole milliseconds.
type Millis time.Duration

// MarshalJSON writes the duration as an integer.
func (m Millis) MarshalJSON() ([]byte, error) {
	return json.Marshal(time.Duration(m).Milliseconds())
}

// UnmarshalJSON reads the integer back as milliseconds, so an event read from a durable store keeps its duration.
func (m *Millis) UnmarshalJSON(data []byte) error {
	var millis int64
	if err := json.Unmarshal(data, &millis); err != nil {
		return fmt.Errorf("a duration must be whole milliseconds: %w", err)
	}
	*m = Millis(time.Duration(millis) * time.Millisecond)
	return nil
}

// Tokens is every token a cost counts against a token budget: plain input, cache writes, cache reads and output.
func (c *Cost) Tokens() int {
	if c == nil {
		return 0
	}
	return c.TokensIn + c.TokensOut + c.CacheWriteTokens + c.CacheReadTokens
}
