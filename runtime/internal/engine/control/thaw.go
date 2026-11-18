package control

import (
	"errors"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/slowtool"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// Shifter is what moves a released run's deadlines on: its pending approvals and its waiting steps.
type Shifter interface {
	PendingApprovals() ([]store.Approval, error)
	ShiftApproval(id string, by time.Duration) (store.Approval, error)
	SaveStep(runID, path string, r store.StepResult) error
}

// Thawed is what a release moved on: the approvals whose wakes are armed again, the waiting steps as saved now, and
// the run's earliest ticket deadline.
type Thawed struct {
	Approvals []store.Approval
	Steps     []store.StepResult
	Deadline  time.Time
}

// HeldFor gives how long a run was held, zero for a run that was not.
func HeldFor(run store.Run, now time.Time) time.Duration {
	if run.HeldAt.IsZero() || now.Before(run.HeldAt) {
		return 0
	}
	return now.Sub(run.HeldAt)
}

// Thaw moves every deadline of a released run on by how long it was held, so each continues from the time it had
// left: the deadline, reminders and escalation of its pending approvals, and the ticket deadline of each waiting step.
func Thaw(s Shifter, run store.Run, saved []store.StepResult, by time.Duration) (Thawed, error) {
	thawed := Thawed{Steps: saved, Deadline: run.Deadline}
	if by <= 0 {
		return thawed, nil
	}
	pending, err := s.PendingApprovals()
	if err != nil {
		return thawed, fmt.Errorf("listing the pending approvals of run %s: %w", run.ID, err)
	}
	found := []error{}
	for _, approval := range pending {
		if approval.RunID != run.ID {
			continue
		}
		moved, err := s.ShiftApproval(approval.ID, by)
		found = append(found, err)
		thawed.Approvals = append(thawed.Approvals, moved)
	}
	thawed.Steps = make([]store.StepResult, 0, len(saved))
	for _, res := range saved {
		moved, waits := slowtool.Shifted(res, by)
		if waits {
			found = append(found, s.SaveStep(run.ID, res.Path, moved))
		}
		thawed.Steps = append(thawed.Steps, moved)
	}
	thawed.Deadline = slowtool.Earliest(thawed.Steps)
	return thawed, errors.Join(found...)
}
