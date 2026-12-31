package engine

import (
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/control"
	"github.com/baori-ai/baori/runtime/internal/engine/listening"
	"github.com/baori-ai/baori/runtime/internal/engine/slowtool"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// KeepTo keeps the engine off every run another version of the guard started, whichever way it is asked to drive one.
// Call it before ResumeLapsed.
func (e *Engine) KeepTo(foreign func(run store.Run) bool) { e.foreign.Store(&foreign) }

// anothers says whether another version of the guard started the run, and tells the log a drive of it was refused.
func (e *Engine) anothers(run store.Run) bool {
	foreign := e.foreign.Load()
	if foreign == nil || !(*foreign)(run) {
		return false
	}
	e.options.Logger.Error("a run of another version is not driven here, the next sweep hands it over",
		slog.String("runId", run.ID), slog.String("version", run.FunctionVersion))
	return true
}

// resumeAnswered goes on with each waiting run whose approval has its answer. An answer is saved before the run goes
// on, so a guard that dies or cannot reach its store between the two leaves the run waiting with nothing to wait for.
// Under a control that keeps answers it does nothing. One run that cannot be read is told, and the pass goes on.
func (e *Engine) resumeAnswered() error {
	if e.control.Keeps() {
		return nil
	}
	found := []error{}
	for after := int64(0); ; {
		page, last, err := e.options.Store.AnsweredApprovals(e.options.Clock.Now(), after, slowtool.Batch)
		if err != nil {
			return errors.Join(append(found, fmt.Errorf("listing the answered approvals of waiting runs: %w", err))...)
		}
		for _, approval := range page {
			found = append(found, e.goOnAnswered(approval))
		}
		if len(page) < slowtool.Batch {
			return errors.Join(found...)
		}
		after = last
	}
}

// goOnAnswered resumes the run of an answered approval when its step still waits, and first writes the answer on the
// step when it never got there. An approval the run went past, or asked again since, changes nothing.
func (e *Engine) goOnAnswered(approval store.Approval) error {
	if e.runs.Busy(approval.RunID) {
		return nil
	}
	run, steps, err := e.options.Store.LoadRun(approval.RunID)
	if err != nil {
		return fmt.Errorf("loading run %s: %w", approval.RunID, err)
	}
	at := stepOf(steps, approval.Path)
	switch {
	case run.Status != store.RunWaiting || at.Status != events.StatusWaiting:
		return nil
	case control.Answered([]store.StepResult{at}):
		e.resume(run.ID)
		return nil
	}
	if asked, err := e.askedAgain(approval); err != nil || asked {
		return err
	}
	if approval.Status == store.ApprovalExpired {
		return e.settler().Settle(listening.Handed{Approval: approval})
	}
	return e.recordAnswer(approval)
}

// resumeLapsed is what the expiry sweep resumes at its slower pace: the running runs whose lease lapsed by now, and the
// waiting ones whose approval is answered.
func (e *Engine) resumeLapsed(now time.Time) error {
	return errors.Join(e.answering().ResumeRunning(now), e.resumeAnswered())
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
func (e *Engine) askedAgain(approval store.Approval) (bool, error) {
	pending, err := e.options.Store.PendingApprovals()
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
