package server

import (
	"net/http"
	"time"

	"github.com/baori-ai/baori/runtime/internal/entrywait"
	"github.com/baori-ai/baori/runtime/internal/mcp"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// taskStanding answers an MCP task status read: the run as it stands at once, its status read from its card on the
// front desk, with when it was created and last moved on, or no run when the caller may not read it.
func (s *Server) taskStanding(r *http.Request, runID string) map[string]any {
	run, steps, readable := s.readableSteps(r, runID)
	if !readable {
		return map[string]any{}
	}
	created, moved := run.Created, s.lastMoved(run, steps)
	if s.waiter != nil {
		if card, err := s.waiter.Status(runID); err == nil {
			run = card
		}
	}
	answer := entrywait.Answer(run)
	answer[mcp.KeyCreatedAt] = created.UTC().Format(time.RFC3339Nano)
	answer[mcp.KeyLastUpdatedAt] = moved.UTC().Format(time.RFC3339Nano)
	return answer
}

// lastMoved is when a run last moved on: its end, read from its last event, or the latest start of a step or hold.
func (s *Server) lastMoved(run store.Run, steps []store.StepResult) time.Time {
	moved := run.Created
	later := func(at time.Time) {
		if at.After(moved) {
			moved = at
		}
	}
	for _, step := range steps {
		later(step.Started)
	}
	later(run.ParkedAt)
	later(run.HeldAt)
	if entrywait.Finished(run.Status) {
		if stream, err := s.options.Store.Events(run.ID, 0); err == nil && len(stream) > 0 {
			later(stream[len(stream)-1].Timestamp.Time)
		}
	}
	return moved
}
