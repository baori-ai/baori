// Package runend holds how a run ends: the output its agent gives and the code a failed run carries.
package runend

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// The codes a general failure of a run can end with.
const (
	// ToolFailed is a step that failed with no failure handling left, a gate that could not be read or a write the
	// guard refused, so every failed run carries a code a person can search by.
	ToolFailed = "tool_failed"
	// Stopped is a run cut off on its own, not by a stop of the engine.
	Stopped = "guard_stopped"
	// Budget is a run stopped by its budget or its agent's month budget.
	Budget = "budget_reached"
)

// Code gives the code a failed run ends with: a general failure, with no code or tool_failed, ends guard_stopped when
// the run was cut off and budget_reached when its budget stopped it. Any other code stays.
func Code(code string, cutOff bool, budgetStopped func() string) string {
	switch {
	case code != "" && code != ToolFailed:
		return code
	case cutOff:
		return Stopped
	case budgetStopped() != "":
		return Budget
	}
	return code
}

// Output asks the worker for the output of the agent p, at path for a child agent and empty for the top one, with the
// context values gives. An agent that declares no output gives none, and the worker is not asked.
func Output(
	ctx context.Context, worker seams.Worker, top string, p *plan.Plan, path string, values func() map[string]any,
) (any, error) {
	if len(p.Output) == 0 && len(p.OutputReads) == 0 {
		return nil, nil
	}
	resp, err := worker.Output(ctx, wire.OutputRequest{Agent: top, Path: path, Context: values()})
	if err != nil {
		return nil, fmt.Errorf("asking for the output of %s: %w", p.Agent, err)
	}
	return resp.Output, nil
}

// Moved regenerates a run's index after its record moved on. The index is a copy of the record, so a failure is logged
// and the run goes on. A guard with no run folders keeps none.
func Moved(folders seams.RunFolders, logger *slog.Logger, runID string) {
	if folders == nil {
		return
	}
	if err := folders.Moved(context.Background(), runID); err != nil {
		logger.Error("the run's index could not be written", slog.String("runId", runID),
			slog.String("error", err.Error()))
	}
}
