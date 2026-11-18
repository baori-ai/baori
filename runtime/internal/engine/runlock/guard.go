package runlock

import (
	"fmt"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// ErrLost marks a write refused because another guard process took the run's lease over.
var ErrLost = fmt.Errorf("the run's lease was lost to another guard process")

// guarded refuses the writes, operations included, of a run whose lease this process lost.
type guarded struct {
	store.Store
	set *Set
}

// Guard gives the store with every step, status, event and operation write of a run refused once its lease was lost.
// A set without leases gives the store as it is.
func (s *Set) Guard(held store.Store) store.Store {
	if s.leases == nil {
		return held
	}
	return guarded{Store: held, set: s}
}

func (g guarded) refused(runID string) error {
	if g.set.Lost(runID) {
		return fmt.Errorf("run %s: %w", runID, ErrLost)
	}
	return nil
}

// SaveStep saves a step unless the run's lease was lost.
func (g guarded) SaveStep(runID, path string, res store.StepResult) error {
	if err := g.refused(runID); err != nil {
		return err
	}
	return g.Store.SaveStep(runID, path, res)
}

// UpdateRun records a run unless its lease was lost.
func (g guarded) UpdateRun(run store.Run) error {
	if err := g.refused(run.ID); err != nil {
		return err
	}
	return g.Store.UpdateRun(run)
}

// AppendEvent appends an event unless the run's lease was lost.
func (g guarded) AppendEvent(runID string, e store.Event) (int, error) {
	if err := g.refused(runID); err != nil {
		return 0, err
	}
	return g.Store.AppendEvent(runID, e)
}

// CreateOperation records an operation unless its run's lease was lost, and keeps which run it is of.
func (g guarded) CreateOperation(op store.Operation) error {
	if err := g.refused(op.RunID); err != nil {
		return err
	}
	if err := g.Store.CreateOperation(op); err != nil {
		return err
	}
	g.set.mu.Lock()
	g.set.ops[op.ID] = op.RunID
	g.set.mu.Unlock()
	return nil
}

// UpdateOperation settles an operation unless it is of a run whose lease was lost: one this process recorded, or one
// still unresolved in that run.
func (g guarded) UpdateOperation(id string, outcome store.Outcome) error {
	g.set.mu.Lock()
	runID, known := g.set.ops[id]
	g.set.mu.Unlock()
	if known {
		if err := g.refused(runID); err != nil {
			return err
		}
	}
	for _, runID := range g.set.lostRuns() {
		open, err := g.Unresolved(runID)
		if err != nil || slices.ContainsFunc(open, func(op store.Operation) bool { return op.ID == id }) {
			return fmt.Errorf("run %s: %w", runID, ErrLost)
		}
	}
	return g.Store.UpdateOperation(id, outcome)
}
