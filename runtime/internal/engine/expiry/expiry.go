// Package expiry settles what the expiry sweep finds due: a reminder or an escalation of a pending approval, and an
// approval past its deadline. Each is written under a free run lock, handed to the drive that holds the run, or
// retried each sweep second.
package expiry

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/control"
	"github.com/baori-ai/baori/runtime/internal/engine/listening"
	"github.com/baori-ai/baori/runtime/internal/engine/runlock"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// Sweep is how often the expiry sweep runs, and how often what was not settled is tried again.
const Sweep = time.Second

// Store is what the sweep reads and sets of the approvals.
type Store interface {
	PendingApprovals() ([]store.Approval, error)
	LoadRun(runID string) (store.Run, []store.StepResult, error)
	ExpireApproval(id string, at time.Time) (store.Approval, bool, error)
	NudgeApproval(id string, at time.Time) (store.Approval, []string, error)
}

// Settler settles what the store settled for an approval into its run.
type Settler struct {
	Store  Store
	Board  *listening.Board
	Runs   *runlock.Set
	Clock  seams.Clock
	Logger *slog.Logger
	// Write writes what was handed under the run's lock, which the settler holds.
	Write func(listening.Handed) error
	// Resume drives the run again after an expiry is written.
	Resume func(runID string)
	// Spawn runs a retry the engine owns, which ends with the engine.
	Spawn func(func(context.Context))
	// Lapsed resumes the running runs whose lease lapsed by the time given, on the turns Pace gives (P3-04).
	Lapsed func(time.Time) error
	Pace   *runlock.Pace
}

// Watch sweeps once a second through the clock until the context ends, logging a sweep that failed.
func (s Settler) Watch(ctx context.Context, sweep func() error) {
	for s.Clock.Sleep(ctx, Sweep) == nil {
		if err := sweep(); err != nil {
			s.Logger.Error("the expiry sweep failed", slog.Any("error", err))
		}
	}
}

// Due tells people of every reminder and escalation that has come due, stops every run whose approval is past its
// deadline at now, then runs the rest of the sweep.
func (s Settler) Due(now time.Time, rest func() []error) error {
	pending, err := s.Store.PendingApprovals()
	if err != nil {
		return fmt.Errorf("listing the approvals: %w", err)
	}
	found := []error{}
	for _, due := range control.Dues(s.Store, pending, now) {
		found = append(found, s.nudge(due.ID, due.NudgeAt), s.expire(due.ID, now))
	}
	found = append(found, rest()...)
	if s.Pace.Due(now) {
		found = append(found, s.Lapsed(now))
	}
	return errors.Join(found...)
}

// RefuseLate stops the run a late answer found still open, so the outcome does not wait for the sweep, and hands back
// the refusal at once, whatever the run is doing. A failure to stop it is logged: the answer is refused whatever
// happens next.
func (s Settler) RefuseLate(approvalID string, at time.Time, refusal error) error {
	if err := s.expire(approvalID, at); err != nil {
		s.Logger.Error("a late answer could not stop its run",
			slog.String("approvalId", approvalID), slog.Any("error", err))
	}
	return refusal
}

// expire sets an approval past its deadline in the store, whose compare-and-set lets one caller win, then has the run
// stop without waiting on its lock (FR-44).
func (s Settler) expire(approvalID string, at time.Time) error {
	approval, moved, err := s.Store.ExpireApproval(approvalID, at)
	if err != nil {
		return fmt.Errorf("expiring an approval: %w", err)
	}
	if !moved {
		return nil
	}
	return s.settle(listening.Handed{Approval: approval})
}

// nudge marks a pending approval's reminder and escalation that are due, each once in the store, then tells people of
// them without waiting on the run's lock.
func (s Settler) nudge(approvalID string, at time.Time) error {
	approval, marked, err := s.Store.NudgeApproval(approvalID, at)
	if err != nil {
		return fmt.Errorf("nudging an approval: %w", err)
	}
	found := []error{}
	for _, kind := range marked {
		found = append(found, s.settle(listening.Handed{Approval: approval, Nudge: kind}))
	}
	return errors.Join(found...)
}

// settle writes what the store settled under a free lock, hands it to the busy drive, or retries it each second.
func (s Settler) settle(h listening.Handed) error {
	if took, err := s.writeIfFree(h); took {
		return err
	}
	if !s.Board.HandOff(h) {
		s.Spawn(func(ctx context.Context) { s.retry(ctx, h) })
	}
	return nil
}

// writeIfFree writes it when the run's lock is free, resuming the run after an expiry, and says whether it was free.
func (s Settler) writeIfFree(h listening.Handed) (bool, error) {
	lock := s.Runs.Of(h.Approval.RunID)
	if !lock.TryLock() {
		return false, nil
	}
	err := s.Write(h)
	lock.Unlock()
	if err == nil && h.Nudge == "" {
		s.Resume(h.Approval.RunID)
	}
	return true, err
}

// retry tries each sweep second for what neither a free lock nor a listening drive took, as in the moment a child of
// a parallel group pauses. On shutdown the drive lets go of the lock, and it is written then.
func (s Settler) retry(ctx context.Context, h listening.Handed) {
	for s.Clock.Sleep(ctx, Sweep) == nil {
		if took, err := s.writeIfFree(h); took {
			s.log(h, err)
			return
		}
		if s.Board.HandOff(h) {
			return
		}
	}
	unlock := s.Runs.Lock(h.Approval.RunID)
	err := s.Write(h)
	unlock()
	s.log(h, err)
}

func (s Settler) log(h listening.Handed, err error) {
	if err != nil {
		s.Logger.Error("an expiry or a nudge could not be written", slog.String("runId", h.Approval.RunID),
			slog.String("approvalId", h.Approval.ID), slog.String("nudge", h.Nudge), slog.Any("error", err))
	}
}
