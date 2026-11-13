// Package grant holds the one rule for connection grants at execute: a tool step on a connection runs only when its
// plan grants that connection at the step's access. Read and write are separate grants.
package grant

import (
	"errors"
	"fmt"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/plan"
)

// ErrNotGranted marks a tool step the guard refused because its plan does not grant the tool's connection.
var ErrNotGranted = errors.New("the connection is not granted")

// Refusal checks a tool step's connection against the grants of its plan. A plan with no connections block grants
// nothing, and a write grant does not cover a read.
func Refusal(p *plan.Plan, s *plan.Step) error {
	if s.Connection == "" {
		return nil
	}
	needed := s.Connection + ":" + s.Access
	if slices.Contains(p.Connections, needed) {
		return nil
	}
	head := fmt.Sprintf("%s runs tool %s on connection %s", p.Agent, s.Tool, s.Connection)
	if len(p.Connections) == 0 {
		return fmt.Errorf("%w: %s, but its plan grants no connections. Add connections: [%s] to agent.yaml and build again",
			ErrNotGranted, head, needed)
	}
	return fmt.Errorf("%w: %s with %s access, which agent.yaml does not grant. Add %s under connections and build again",
		ErrNotGranted, head, s.Access, needed)
}

// MemoryRefusal checks a memory line against the memory grants of its plan: a recall needs read, a remember or a
// forget needs write, and a write grant reads nothing.
func MemoryRefusal(p *plan.Plan, s *plan.Step) error {
	access := accessRead
	if s.Verb == plan.VerbRemember || s.Verb == plan.VerbForget {
		access = plan.AccessWrite
	}
	needed := s.Memory + ":" + access
	if slices.Contains(p.Memory, needed) {
		return nil
	}
	return fmt.Errorf("%w: %s runs %s on memory %s, which agent.yaml does not grant. Add %s under memory and build "+
		"again", ErrNotGranted, p.Agent, s.Verb, s.Memory, needed)
}

// KnowledgeRefusal checks a search against the knowledge grants of its plan. A set is only ever read by an agent.
func KnowledgeRefusal(p *plan.Plan, s *plan.Step) error {
	needed := s.Set + ":" + accessRead
	if s.Verb == plan.VerbSearch && slices.Contains(p.Knowledge, needed) {
		return nil
	}
	if s.Verb != plan.VerbSearch {
		return fmt.Errorf("%w: %s runs %s on knowledge %s, and an agent only reads a knowledge set", ErrNotGranted,
			p.Agent, s.Verb, s.Set)
	}
	return fmt.Errorf("%w: %s searches knowledge %s, which agent.yaml does not grant. Add %s under knowledge and "+
		"build again", ErrNotGranted, p.Agent, s.Set, needed)
}

const accessRead = "read"
