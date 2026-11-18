// Package control is where the engine meets Pause, Stop and Emergency stop: the gate at the one checked start, the
// checkpoint between steps, and what a control does to waiting, parked, queued and held runs. It reads the control
// state only through the seams.Controls seam, never the controls package, so nothing in the engine assumes where a
// control came from.
package control

import (
	"errors"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// ErrControlled marks work a control refused; match it with errors.Is.
var ErrControlled = errors.New("a control is in force")

// RefusedError is a new run or an answer a control refused, with the fixed sentence the caller reads.
type RefusedError struct {
	Action   string
	Sentence string
}

// Error gives the sentence.
func (e *RefusedError) Error() string {
	return e.Sentence
}

// Is matches ErrControlled.
func (e *RefusedError) Is(target error) bool {
	return target == ErrControlled
}

// Gate asks the control in force about one column at a time. A gate over no controls answers as today.
type Gate struct {
	controls seams.Controls
}

// New gives the gate over a controls seam, which may be nil.
func New(controls seams.Controls) Gate {
	return Gate{controls: controls}
}

// Verdict reads what the control in force does to a column now. A state that cannot be read is told as an error.
func (g Gate) Verdict(column string) (seams.Verdict, error) {
	if g.controls == nil {
		return seams.Verdict{Outcome: seams.OutcomeAsToday}, nil
	}
	verdict, err := g.controls.Verdict(column)
	if err != nil {
		return seams.Verdict{}, fmt.Errorf("%w: the control state could not be read: %w", ErrControlled, err)
	}
	return verdict, nil
}

// AtOnce refuses a new run under a control that refuses it at once, before any plan or input check.
func (g Gate) AtOnce() error {
	verdict, err := g.Verdict(seams.ColumnNewRuns)
	if err != nil || verdict.Outcome != seams.OutcomeRefuseAtOnce {
		return err
	}
	return &RefusedError{Action: verdict.Action, Sentence: verdict.Sentence}
}

// Start decides a new run after its checks: refused, queued for later, or started as today.
func (g Gate) Start() (bool, error) {
	verdict, err := g.Verdict(seams.ColumnNewRuns)
	if err != nil {
		return false, err
	}
	switch verdict.Outcome {
	case seams.OutcomeRefuse, seams.OutcomeRefuseAtOnce:
		return false, &RefusedError{Action: verdict.Action, Sentence: verdict.Sentence}
	case seams.OutcomeQueue:
		return true, nil
	}
	return false, nil
}

// Checkpoint gives what a running run does at its next checkpoint: go on, or stop or hold with the verdict. A state
// that cannot be read lets the run go on, as a step already under way is never cut.
func (g Gate) Checkpoint() (seams.Verdict, bool) {
	verdict, err := g.Verdict(seams.ColumnRunningWork)
	if err != nil {
		return seams.Verdict{}, false
	}
	return verdict, verdict.Outcome == seams.OutcomeStop || verdict.Outcome == seams.OutcomeHold
}

// Keeps tells whether an answer that arrives is kept and not delivered now: under Pause until Unpause, under
// Emergency stop until its run is released.
func (g Gate) Keeps() bool {
	verdict, err := g.Verdict(seams.ColumnTickets)
	return err != nil || verdict.Outcome == seams.OutcomeKeep || verdict.Outcome == seams.OutcomeHold
}

// Answer refuses an answer that arrives under a control that refuses tickets, as Stop does; under Pause and Emergency
// stop it is taken and kept.
func (g Gate) Answer() error {
	verdict, err := g.Verdict(seams.ColumnTickets)
	if err != nil || verdict.Outcome != seams.OutcomeRefuse {
		return err
	}
	return &RefusedError{Action: verdict.Action, Sentence: verdict.Sentence}
}

// Answered tells whether a run waits on an approval that is answered, so it goes on once the control lets it.
func Answered(saved []store.StepResult) bool {
	for _, res := range saved {
		if res.Answered != nil && res.Answered.Status != store.ApprovalPending {
			return true
		}
	}
	return false
}

// Reason gives the reason a control leaves on a run: the control, who applied it, and the reason given.
func Reason(verdict seams.Verdict) string {
	reason := fmt.Sprintf("%s by %s", verdict.Name, verdict.Who)
	if verdict.Reason != "" {
		reason += ": " + verdict.Reason
	}
	return reason
}
