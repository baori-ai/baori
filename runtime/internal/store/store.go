// Package store holds the Store interface, the seam a durable store plugs into later, and the records it keeps.
package store

import (
	"errors"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
)

// Event is the record AppendEvent stores: one line of a run's stream.
type Event = events.Event

// Store keeps everything a run needs to survive a pause. Every run status change goes through it.
type Store interface {
	CreateRun(Run) error
	UpdateRun(Run) error
	Runs(status string) ([]Run, error)
	SaveStep(runID, path string, r StepResult) error
	LoadRun(runID string) (Run, []StepResult, error)
	AppendEvent(runID string, e Event) (seq int, err error)
	Events(runID string, from int) ([]Event, error)
	CreateOperation(Operation) error
	UpdateOperation(id string, outcome Outcome) error
	Unresolved(runID string) ([]Operation, error)
	ClaimUnique(tool string, key []string, opID string) (bool, error)
	CreateApproval(Approval) error
	AnswerApproval(id string, a Answer) (Approval, error)
	PendingApprovals() ([]Approval, error)
	// Approval reads one approval whatever its status.
	Approval(id string) (Approval, error)
	ExpireApproval(id string, at time.Time) (Approval, bool, error)
	// NudgeApproval marks the reminder and the escalation of a pending approval that are due by the given time, each once,
	// and lists the ones this call marked.
	NudgeApproval(id string, at time.Time) (Approval, []string, error)
	SaveOutbox(Message) error
	Outbox() ([]Message, error)
}

// The errors a store reports; match them with errors.Is.
var (
	ErrNotFound        = errors.New("not found")
	ErrExists          = errors.New("already exists")
	ErrDigestChanged   = errors.New("the input changed under the same operation id")
	ErrSettled         = errors.New("the operation already has its answer")
	ErrAlreadyAnswered = errors.New("already answered")
	ErrNoSuchSlot      = errors.New("no such approver slot")
	ErrNotChangeable   = errors.New("this field may not be changed")
	ErrRaised          = errors.New("a change must keep a number between zero and what was proposed")
	ErrStaleRevision   = errors.New("the values changed since this answer's revision")
	ErrApprovalExpired = errors.New("the time to answer ran out")
)

// LateAnswer is the refusal of an answer at or after an approval's deadline. It matches ErrApprovalExpired, and its
// sentence is what the person who answered reads.
type LateAnswer struct {
	ID        string
	ExpiresAt time.Time
}

// Error gives the sentence.
func (e *LateAnswer) Error() string {
	return fmt.Sprintf("approval %s: the time to answer ran out at %s, and the run stopped",
		e.ID, e.ExpiresAt.UTC().Format(time.RFC3339))
}

// Is matches ErrApprovalExpired.
func (e *LateAnswer) Is(target error) bool {
	return target == ErrApprovalExpired
}
