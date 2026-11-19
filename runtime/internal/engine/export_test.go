package engine

import "github.com/baori-ai/baori/runtime/internal/engine/planpath"

// FenceOnEntry reads the fence a parallel group would hold if the run entered it now, from the run's saved results.
func (e *Engine) FenceOnEntry(runID, path string) (string, error) {
	r, err := e.load(runID)
	if err != nil {
		return "", err
	}
	return r.parallelFrame(at{step: planpath.StepAt(r.top, path), path: path}).fence.RaisedBy(), nil
}

// HoldRun takes a run's lock the way an answer or a delivery holds it for a moment, and gives back the release.
func (e *Engine) HoldRun(runID string) func() {
	return e.runs.Lock(runID)
}
