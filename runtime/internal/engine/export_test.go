package engine

// FenceOnEntry reads the fence a parallel group would hold if the run entered it now, from the run's saved results.
func (e *Engine) FenceOnEntry(runID, path string) (string, error) {
	r, err := e.load(runID)
	if err != nil {
		return "", err
	}
	return r.parallelFrame(at{step: r.stepAt(path), path: path}).fence.raisedBy(), nil
}
