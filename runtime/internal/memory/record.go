// Package memory holds the guard's memory rules. A driver is simple storage; the guard merges, counts, appends, caps,
// labels, stamps and dates every record here before a driver sees it.
package memory

import (
	"encoding/json"
	"fmt"
	"maps"
	"time"

	"github.com/baori-ai/baori/runtime/internal/memory/wire"
)

// Writer says who wrote a record and when (rule 12): the guard's clock, the run, the agent and its version.
type Writer struct {
	Now          time.Time
	Run          string
	Agent        string
	AgentVersion string
}

// Shape is what the guard reads of a memory's shape: each field's default, the most items a list field holds and the
// fields whose data class is personal. MaxKb is the size cap of one record the memory step carries, 0 meaning 2 KB.
type Shape struct {
	Defaults map[string]any
	MaxItems map[string]int
	Personal map[string]bool
	MaxKb    int
}

// ShapeOf reads the shape the plan carries on a memory step.
func ShapeOf(schema json.RawMessage) (Shape, error) {
	var parsed struct {
		Properties map[string]struct {
			Default   any    `json:"default"`
			MaxItems  *int   `json:"maxItems"`
			DataClass string `json:"dataClass"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(schema, &parsed); err != nil {
		return Shape{}, fmt.Errorf("the memory shape cannot be read: %w", err)
	}
	shape := Shape{Defaults: map[string]any{}, MaxItems: map[string]int{}, Personal: map[string]bool{}}
	for name, field := range parsed.Properties {
		if field.DataClass == personal {
			shape.Personal[name] = true
		}
		if field.Default != nil {
			shape.Defaults[name] = field.Default
		}
		if field.MaxItems != nil {
			shape.MaxItems[name] = *field.MaxItems
		}
	}
	return shape, nil
}

// Recall gives the fields a recall returns: the stored ones over the shape's defaults, so a subject seen for the first
// time is simply the defaults and a recall never returns nothing.
func Recall(body wire.Body, found bool, shape Shape) map[string]any {
	fields := maps.Clone(shape.Defaults)
	if fields == nil {
		fields = map[string]any{}
	}
	if found {
		maps.Copy(fields, body.Fields)
	}
	return fields
}

// The provenance an agent's write carries, the same words as the hooks layer's OriginRun and StateApproved: an agent
// writes in the open, so its record is readable.
const (
	OriginRun     = "run"
	StateApproved = "approved"
)

// stamped is the envelope after a write: when, which run and which agent version last wrote the record, and its
// provenance, origin run, so a learned entry or a person's correction an agent writes over no longer claims either.
func stamped(envelope wire.Envelope, by Writer) wire.Envelope {
	envelope.Written = by.Now.UTC()
	envelope.Run = by.Run
	envelope.Agent = by.Agent
	envelope.AgentVersion = by.AgentVersion
	envelope.WrittenBy = ""
	envelope.Learning = &wire.Learning{State: StateApproved, Origin: OriginRun}
	if envelope.Trust == nil {
		envelope.Trust = map[string]string{}
	}
	return envelope
}
