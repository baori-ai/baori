package runlock

import (
	"context"
	"errors"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// ErrStopping marks a write refused because the engine is stopping.
var ErrStopping = errors.New("the guard is stopping, so the run is left to resume at the next start")

// stopGuarded refuses every step, status and event write, every new operation and every operation settling, once the
// engine is stopping, so a clean stop leaves each run as a crash at that moment would: running, to be resumed from its
// record. An operation stays sent while its step result is refused, so the restart reconciles it and never sends the
// write again under a new id (INV-5).
type stopGuarded struct {
	store.Store
	stopping *atomic.Bool
}

// Stopping gives the store with every run write refused once stopping is set (P3-06).
func Stopping(held store.Store, stopping *atomic.Bool) store.Store {
	return stopGuarded{Store: held, stopping: stopping}
}

func (g stopGuarded) refused() error {
	if g.stopping.Load() {
		return ErrStopping
	}
	return nil
}

// SaveStep saves a step unless the engine is stopping.
func (g stopGuarded) SaveStep(runID, path string, res store.StepResult) error {
	if err := g.refused(); err != nil {
		return err
	}
	return g.Store.SaveStep(runID, path, res)
}

// UpdateRun updates a run unless the engine is stopping.
func (g stopGuarded) UpdateRun(run store.Run) error {
	if err := g.refused(); err != nil {
		return err
	}
	return g.Store.UpdateRun(run)
}

// AppendEvent appends an event unless the engine is stopping.
func (g stopGuarded) AppendEvent(runID string, e store.Event) (int, error) {
	if err := g.refused(); err != nil {
		return 0, err
	}
	return g.Store.AppendEvent(runID, e)
}

// UpdateOperation settles an operation unless the engine is stopping.
func (g stopGuarded) UpdateOperation(id string, outcome store.Outcome) error {
	if err := g.refused(); err != nil {
		return err
	}
	return g.Store.UpdateOperation(id, outcome)
}

// CreateOperation records a new operation unless the engine is stopping.
func (g stopGuarded) CreateOperation(op store.Operation) error {
	if err := g.refused(); err != nil {
		return err
	}
	return g.Store.CreateOperation(op)
}

// Pace lets the sweep resume the running runs whose lease lapsed at most once a third of the lease term, and never once
// the engine is stopping.
type Pace struct {
	last     atomic.Int64
	stopping *atomic.Bool
}

// NewPace gives a pace whose first turn comes a third of the lease term after start.
func NewPace(start time.Time, stopping *atomic.Bool) *Pace {
	p := &Pace{stopping: stopping}
	p.last.Store(start.UnixNano())
	return p
}

// Due tells whether this sweep takes the turn, and marks it taken. A nil pace never does.
func (p *Pace) Due(now time.Time) bool {
	if p == nil || p.stopping.Load() {
		return false
	}
	last := p.last.Load()
	return now.Sub(time.Unix(0, last)) >= Term/3 && p.last.CompareAndSwap(last, now.UnixNano())
}

// Stopped tells whether a drive ended because the engine itself is stopping, rather than for the run's own reason, and
// logs that the run stays running.
func Stopped(ctx context.Context, stopping *atomic.Bool, logger *slog.Logger, runID string) bool {
	if !stopping.Load() || ctx.Err() == nil {
		return false
	}
	logger.Info("the guard stopped, so the run stays running and resumes at the next start", slog.String("runId", runID))
	return true
}
