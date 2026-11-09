package engine

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// ErrNotGranted marks a tool step the guard refused because its plan does not grant the tool's connection.
var ErrNotGranted = errors.New("the connection is not granted")

// planAround is the plan a step belongs to: the nearest sub-agent above it, or the top plan. A sub-agent's tools run
// on that sub-agent's own grants.
func (r *runner) planAround(path string) *plan.Plan {
	for at := parentPath(path); at != ""; at = parentPath(at) {
		if s := r.stepAt(at); s != nil && s.Kind == plan.KindAgent && s.Plan != nil {
			return s.Plan
		}
	}
	return r.top
}

// runGrantedTool refuses a tool step whose connection its plan does not grant, before any call to the worker, so the
// tool never runs. Every other tool step runs as before.
func (r *runner) runGrantedTool(ctx context.Context, a at) store.StepResult {
	if err := grantRefusal(r.planAround(a.path), a.step); err != nil {
		return failureOf(err, 0)
	}
	return r.runTool(ctx, a)
}

// grantRefusal checks a tool step's connection against the grants of its plan. Read and write are separate grants, so
// a write grant does not cover a read. A plan with no connections block grants nothing.
func grantRefusal(p *plan.Plan, s *plan.Step) error {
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
