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
