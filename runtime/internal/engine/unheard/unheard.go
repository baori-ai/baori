// Package unheard finds the waiting runs that never heard of their answer. An answer is saved before the run goes on,
// so a guard that dies or cannot reach its store between the two leaves the run waiting with nothing to wait for.
package unheard

import (
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/control"
	"github.com/baori-ai/baori/runtime/internal/engine/slowtool"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// Store is what a pass reads.
type Store interface {
	AnsweredApprovals(now time.Time, after int64, limit int) ([]store.Approval, int64, error)
	PendingApprovals() ([]store.Approval, error)
	LoadRun(id string) (store.Run, []store.StepResult, error)
}

// Sweep goes on with each waiting run whose approval has its answer. Keeps says whether a control keeps answers now,
// Expire and Record write an answer on the step that never got it, and Failed is told of each run the pass could not
// serve.
type Sweep struct {
	Store  Store
	Now    func() time.Time
	Keeps  func() bool
	Busy   func(runID string) bool
	Resume func(runID string)
	Expire func(approval store.Approval) error
	Record func(approval store.Approval) error
	Failed func(runID string, err error)
}

// Pass goes through every page once. Under a control that keeps answers it does nothing. A run that cannot be read or
// written is told to Failed and the pass goes on, so one run never stops a start; only a list that cannot be read is an
// error.
func (s Sweep) Pass() error {
	if s.Keeps() {
		return nil
	}
	for after := int64(0); ; {
		page, last, err := s.Store.AnsweredApprovals(s.Now(), after, slowtool.Batch)
		if err != nil {
			return fmt.Errorf("listing the answered approvals of waiting runs: %w", err)
		}
		for _, approval := range page {
			if err := s.goOn(approval); err != nil {
				return err
			}
		}
		if len(page) < slowtool.Batch {
			return nil
		}
		after = last
	}
}

// goOn resumes the run of an answered approval when its step still waits, and first writes the answer on the step when
// it never got there. An approval the run went past, or asked again since, changes nothing. Its error is a list that
// cannot be read, and what is wrong with the one run goes to Failed.
func (s Sweep) goOn(approval store.Approval) error {
	if s.Busy(approval.RunID) {
		return nil
	}
	run, steps, err := s.Store.LoadRun(approval.RunID)
	if err != nil {
		s.Failed(approval.RunID, fmt.Errorf("loading run %s: %w", approval.RunID, err))
		return nil
	}
	at := stepOf(steps, approval.Path)
	switch {
	case run.Status != store.RunWaiting || at.Status != events.StatusWaiting:
		return nil
	case control.Answered([]store.StepResult{at}):
		s.Resume(run.ID)
		return nil
	}
	if asked, err := s.askedAgain(approval); err != nil || asked {
		return err
	}
	write := s.Record
	if approval.Status == store.ApprovalExpired {
		write = s.Expire
	}
	if err := write(approval); err != nil {
		s.Failed(approval.RunID, err)
	}
	return nil
}

func stepOf(steps []store.StepResult, path string) store.StepResult {
	for _, step := range steps {
		if step.Path == path {
			return step
		}
	}
	return store.StepResult{}
}

// askedAgain says whether a newer approval of the same step still waits for its answer.
func (s Sweep) askedAgain(approval store.Approval) (bool, error) {
	pending, err := s.Store.PendingApprovals()
	if err != nil {
		return false, fmt.Errorf("listing the pending approvals of run %s: %w", approval.RunID, err)
	}
	for _, one := range pending {
		if one.RunID == approval.RunID && one.Path == approval.Path {
			return true, nil
		}
	}
	return false, nil
}
