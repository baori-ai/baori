// Package store holds the Store interface, the one seam the memory, embedded and Postgres stores sit behind, and the
// records it keeps.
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
	Claims
	Controls
	ConsoleSessions
	CreateRun(Run) error
	UpdateRun(Run) error
	Runs(status string) ([]Run, error)
	// PinnedRuns counts the runs that are not finished by the release they started on.
	PinnedRuns() (PinnedRuns, error)
	// RunsOn lists the runs that are not finished and started on a release, by id, after an id and at most limit.
	RunsOn(digest, after string, limit int) ([]string, error)
	SaveStep(runID, path string, r StepResult) error
	LoadRun(runID string) (Run, []StepResult, error)
	// Step reads one step result of a run by its path, and only it; a missing run or step is not found.
	Step(runID, path string) (StepResult, error)
	AppendEvent(runID string, e Event) (seq int, err error)
	Events(runID string, from int) ([]Event, error)
	CreateOperation(Operation) error
	UpdateOperation(id string, outcome Outcome) error
	// Operation reads one operation whatever its status, with the answer it kept; a missing one is not found.
	Operation(id string) (Operation, error)
	Unresolved(runID string) ([]Operation, error)
	// Unanswered lists a run's operations that are done with no kept answer: rows an older guard wrote, or erased ones.
	Unanswered(runID string) ([]Operation, error)
	ClaimUnique(tool string, key []string, opID string) (bool, error)
	CreateApproval(Approval) error
	AnswerApproval(id string, a Answer) (Approval, error)
	PendingApprovals() ([]Approval, error)
	// AnsweredApprovals lists a page of the approvals that are no longer pending of waiting runs whose run lease lapsed
	// by now or that hold none, in the order they were created, after the position given, at most limit. It gives the
	// position of the last one listed.
	AnsweredApprovals(now time.Time, after int64, limit int) ([]Approval, int64, error)
	// Approval reads one approval whatever its status.
	Approval(id string) (Approval, error)
	ExpireApproval(id string, at time.Time) (Approval, bool, error)
	// NudgeApproval marks the reminder and the escalation of a pending approval that are due by the given time, each once,
	// and lists the ones this call marked.
	NudgeApproval(id string, at time.Time) (Approval, []string, error)
	SaveOutbox(Message) error
	Outbox() ([]Message, error)
	// Repeat reads the run a repeat key started within its window; an expired record is not found.
	Repeat(scope, key string, now time.Time) (Repeat, bool, error)
	// SaveRepeat remembers the run a repeat key started until the record expires.
	SaveRepeat(Repeat) error
	// ClaimRepeat claims a repeat key with a pending record, its run id empty, when no live record holds the key, in one
	// atomic step, so two guards on one store never both claim it. It gives the record that holds the key and whether
	// this call claimed it.
	ClaimRepeat(claim Repeat, now time.Time) (Repeat, bool, error)
	// SettleRepeat keeps the run a claim started, only while the key still holds that claim: a pending record whose
	// lease, the claim's owner token, is the one given. It says false and writes nothing when another took it over.
	SettleRepeat(record Repeat, lease time.Time) (bool, error)
	// ForgetRepeat drops the pending claim of a repeat key whose run did not start, only while it is still the claim
	// whose lease is given, and leaves a record with a run or a claim another guard took over.
	ForgetRepeat(scope, key string, lease time.Time) error
	// TakeToken reads a rate limit bucket and, when the take spends, spends one token of it, in one atomic step.
	TakeToken(take Take) (Taken, error)
	// SaveCard records an approval card a channel posted, or its new state: one record per approval, connection and
	// revision.
	SaveCard(Card) error
	// Cards lists the cards of an approval, oldest first.
	Cards(approvalID string) ([]Card, error)
	// TagSubject records that a run touched a subject, named by its kind and digest, never its id (rule 13).
	TagSubject(runID, subject string) error
	// RunsAbout lists the runs tagged with a subject, oldest first.
	RunsAbout(subject string) ([]Run, error)
	// EraseContent removes the stored content of a run: its input and result, what each step took and gave, and the
	// content its events carry. What ran and when stays.
	EraseContent(runID string) error
	// SearchRuns gives one page of the runs a query matches, newest first, each with its error code and cost.
	SearchRuns(q RunQuery) (RunPage, error)
	// RunCodes lists the error codes the runs of the given agents ended with, all agents when none, with run counts.
	RunCodes(agents []string) ([]CodeCount, error)
	// Close lets the store go: a durable store flushes and releases its file or connection.
	Close() error
}

// The errors a store reports; match them with errors.Is.
var (
	ErrNotFound        = errors.New("not found")
	ErrExists          = errors.New("already exists")
	ErrDigestChanged   = errors.New("the input changed under the same operation id")
	ErrSettled         = errors.New("the operation already has its answer")
	ErrAlreadyAnswered = errors.New("already answered")
	ErrHeldFull        = errors.New("too many early answers are held for this step; retry later")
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

// SpendFormat is the spend record format version this guard reads. An entry of any other version fails closed.
const SpendFormat = 1

// The kinds of spend entry.
const (
	SpendReserve = "reserve"
	SpendSettle  = "settle"
	SpendRelease = "release"
	SpendStep    = "step"
	SpendTime    = "time"
)

// SpendEntry is one line of the month spend record: a reservation, its settlement or release, a started step, or a
// stretch of run time. It holds amounts, tokens, ids and times only, never a key, a prompt or a model answer.
type SpendEntry struct {
	Format   int          `json:"format"`
	Kind     string       `json:"kind"`
	Agent    string       `json:"agent"`
	Month    string       `json:"month"`
	Run      string       `json:"run,omitempty"`
	Step     string       `json:"step,omitempty"`
	Call     string       `json:"call,omitempty"`
	Cost     *events.Cost `json:"cost,omitempty"`
	Estimate bool         `json:"estimate,omitempty"`
	Owner    string       `json:"owner,omitempty"`
	Millis   int64        `json:"millis,omitempty"`
	At       time.Time    `json:"at"`
}

// MonthTotal is what an agent's month holds: settled and reserved spend, started steps and run time.
type MonthTotal struct {
	Cost  *events.Cost
	Steps int
	Time  time.Duration
}

// Spend keeps every agent's month spend across runs and guard restarts.
type Spend interface {
	// Reserve records a reservation when fits says the month total with it is within the limit, as one act with every
	// other writer, and gives the month total it was checked against.
	Reserve(e SpendEntry, fits func(MonthTotal) bool) (MonthTotal, bool, error)
	// Append records a settlement, a release, a started step or a stretch of run time.
	Append(e SpendEntry) error
	// Month reads an agent's total for one UTC calendar month, such as 2026-11.
	Month(agent, month string) (MonthTotal, error)
}

// ErrSpendUnreadable marks a spend record this guard cannot trust, such as one of an unknown format version. A budget
// check reads it as reached, never as zero spend.
var ErrSpendUnreadable = errors.New("the spend record cannot be read")

// MonthOf names the UTC calendar month of a time.
func MonthOf(at time.Time) string {
	return at.UTC().Format("2006-01")
}
