package store

import (
	"bytes"
	"encoding/json"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// The statuses a run moves through.
const (
	RunRunning   = "running"
	RunWaiting   = "waiting"
	RunParked    = "parked"
	RunCompleted = "completed"
	RunStopped   = "stopped"
	RunFailed    = "failed"
	// RunSkipped is a scheduled time that started nothing; Reason says why.
	RunSkipped = "skipped"
	// RunQueued is a new run that came under Pause, kept with its input and started on Unpause.
	RunQueued = "queued"
	// RunHeld is a run Emergency stop holds, not cancelled, until it is released or cancelled.
	RunHeld = "held"
)

// StepRefused is the outcome of a step the guard refused. It is not a failure: a fallback never runs after it.
// StepRunning marks a group whose children are still under way.
const (
	StepRefused = "refused"
	StepRunning = "running"
)

// The statuses of a write operation.
const (
	OpPending = "pending"
	OpSent    = "sent"
	OpDone    = "done"
	OpFailed  = "failed"
	OpUnknown = "unknown"
)

// The statuses of an approval, and the decisions of an answer.
const (
	ApprovalPending  = "pending"
	ApprovalApproved = "approved"
	ApprovalDeclined = "declined"
	ApprovalExpired  = "expired"
)

// The nudges a pending approval gets when they come due, each once.
const (
	NudgeRemind   = "remind"
	NudgeEscalate = "escalate"
)

// Run is one execution of a plan, pinned to the plan and the worker generation it started on.
type Run struct {
	ID    string `json:"id"`
	Agent string `json:"agent"`
	// Tenant is the tenant the run belongs to; a run created without one is kept as the default tenant.
	Tenant   string          `json:"tenant"`
	ThreadID string          `json:"threadId"`
	Mode     string          `json:"mode"`
	Status   string          `json:"status"`
	Input    any             `json:"input,omitempty"`
	Result   any             `json:"result,omitempty"`
	Plan     json.RawMessage `json:"-"`
	TraceID  string          `json:"traceId"`
	RootSpan string          `json:"rootSpan"`
	Created  time.Time       `json:"created"`
	Worker   int             `json:"worker,omitempty"`
	Actor    events.Actor    `json:"actor"`
	Entry    string          `json:"entry,omitempty"`
	Reason   string          `json:"reason,omitempty"`
	// Steps counts the steps the run started on the live path, a retry not counted again.
	Steps int `json:"steps,omitempty"`
	// Active is how long the run ran before its current stretch, not counting time it waited on a person.
	Active time.Duration `json:"active,omitempty"`
	// ParkedAt is when the run parked at its budget, zero when it is not parked there.
	ParkedAt time.Time `json:"parkedAt,omitzero"`
	// Raised holds the run and month envelopes a person raised while the run was parked, by envelope name.
	Raised map[string]*plan.Envelope `json:"raised,omitempty"`
	// Finish is set once a person let the parked step finish: only that step runs, and then the run ends. It is saved
	// with the run's new status, so a guard that dies while the step runs still ends the run after it.
	Finish *Finish `json:"finish,omitempty"`
	// HeldFrom is the status a held run had before Emergency stop held it, and goes back to on release.
	HeldFrom string `json:"heldFrom,omitempty"`
	// HeldAt is when Emergency stop held the run, so its deadlines continue on release from the time they had left.
	HeldAt time.Time `json:"heldAt,omitzero"`
	// Deadline is the earliest deadline of the run's steps that wait on a slow tool's ticket, zero when none does.
	Deadline time.Time `json:"deadline,omitzero"`
	// Delivery is where the run's outcome is sent when it ends, nil when the caller asked for no delivery.
	Delivery *Delivery `json:"delivery,omitempty"`
	// Disclosure is the sentence the calling app shows a person first, that this is an AI agent; empty when an earlier
	// run of the conversation completed with it, or the agent talks to nobody.
	Disclosure string `json:"disclosure,omitempty"`
	// KnowledgeStore names the knowledge store a knowledge sync writes to. It is empty for any other run, and for a sync
	// an older guard started.
	KnowledgeStore string `json:"knowledgeStore,omitempty"`
	// Origin is what the run started on. A store keeps the one of the run's creation, whatever an update says.
	Origin
}

// Finish names the step of a parked run that may finish, and who said so.
type Finish struct {
	Step string `json:"step"`
	By   string `json:"by"`
}

// ReasonFinished is the reason of a run that stopped because a person let only its parked step finish.
const ReasonFinished = "budget-finished"

// ReasonBudget is the reason of a run waiting at its budget for a person to raise the limit or stop it.
const ReasonBudget = "budget"

// ReasonInterrupted is the reason of a run the guard found running when it started: the guard had stopped under it,
// and it is not resumed.
const ReasonInterrupted = "interrupted"

// StepResult is what a step left behind: enough to skip it and rebuild the context on resume.
type StepResult struct {
	Path      string `json:"path"`
	Status    string `json:"status"`
	Attempt   int    `json:"attempt"`
	Input     any    `json:"input,omitempty"`
	Output    any    `json:"output,omitempty"`
	Untrusted bool   `json:"untrusted,omitempty"`
	// UntrustedFields names the fields of an output that are untrusted when the output as a whole is not, as a recall
	// gives them.
	UntrustedFields []string     `json:"untrustedFields,omitempty"`
	Cost            *events.Cost `json:"cost,omitempty"`
	Error           string       `json:"error,omitempty"`
	Started         time.Time    `json:"started"`
	SpanID          string       `json:"spanId,omitempty"`
	NoFallback      bool         `json:"noFallback,omitempty"`
	// Parked names the envelope an AI step parked at, waiting for a person to raise it or stop the run.
	Parked string `json:"parked,omitempty"`
	// ParkedField names the field of that envelope it reached, money or tokens, the one a raise changes.
	ParkedField string `json:"parkedField,omitempty"`
	// ParkedWorst is the worst case of the call that did not fit, so letting the step finish is checked before it runs.
	ParkedWorst *events.Cost `json:"parkedWorst,omitempty"`
	// Resumed marks an AI step set to run again after a raise. It took its step of the steps budget when it first
	// started, so it takes none again.
	Resumed     bool            `json:"resumed,omitempty"`
	Unreachable bool            `json:"unreachable,omitempty"`
	GateUnread  bool            `json:"gateUnread,omitempty"`
	CutOff      bool            `json:"cutOff,omitempty"`
	StoppedBy   *events.StepRef `json:"stoppedBy,omitempty"`
	Awaiting    string          `json:"awaiting,omitempty"`
	// Took names the held early answer this step took, marked delivered when this result is saved.
	Took     *Took     `json:"took,omitempty"`
	Binding  *Binding  `json:"binding,omitempty"`
	Answered *Approval `json:"answered,omitempty"`
	// Expired marks a slow step failed because its ticket deadline passed with no answer kept.
	Expired bool `json:"expired,omitempty"`
	// Operation is the operation id of a slow write, kept so a retry after its ticket deadline goes under it again.
	Operation string `json:"operation,omitempty"`
	// HandedOver marks a failed step whose line handed the run to a team that was told.
	HandedOver bool `json:"handedOver,omitempty"`
}

// WithPaths gives the step results kept by path, each carrying its path, which a result saved in memory does not.
func WithPaths(saved map[string]StepResult) []StepResult {
	found := make([]StepResult, 0, len(saved))
	for path, res := range saved {
		res.Path = path
		found = append(found, res)
	}
	return found
}

// Binding is what an answered approval authorises: one operation, with exactly this input.
type Binding struct {
	Path        string         `json:"path"`
	OperationID string         `json:"operationId"`
	Digest      string         `json:"digest"`
	Input       map[string]any `json:"input"`
	// Skipped marks what a skipped approval recorded. It has no operation id: that is minted at the send.
	Skipped bool `json:"skipped,omitempty"`
	// Unordered names the fields the answer changed that have no order, so every later conditioned approval of the
	// write is asked whatever its condition says.
	Unordered []string `json:"unordered,omitempty"`
}

// Operation is the write-ahead record of one write: it exists before the request leaves.
type Operation struct {
	ID      string    `json:"id"`
	RunID   string    `json:"runId"`
	Path    string    `json:"path"`
	Attempt int       `json:"attempt"`
	Tool    string    `json:"tool"`
	Digest  string    `json:"digest"`
	Status  string    `json:"status"`
	Key     []string  `json:"key,omitempty"`
	Created time.Time `json:"created"`
	// Answer is the write's output, kept in the update that records it done, so a run that comes back after a crash
	// gives it again and sends nothing. Erasing a run's content removes it.
	Answer json.RawMessage `json:"answer,omitempty"`
	// Facts is what the answer said beside its output. A row an older guard wrote has none.
	Facts *AnswerFacts `json:"facts,omitempty"`
}

// AnswerFacts is what a kept answer holds beside its output, so a replay gives the same step result.
type AnswerFacts struct {
	Untrusted bool         `json:"untrusted,omitempty"`
	Cost      *events.Cost `json:"cost,omitempty"`
	Ticket    *KeptTicket  `json:"ticket,omitempty"`
}

// KeptTicket is the ticket a slow write left open: the attempt it was minted for and when it closes.
type KeptTicket struct {
	Attempt  int       `json:"attempt"`
	Deadline time.Time `json:"deadline"`
}

// Take moves an operation to an outcome. One that failed, or is done with its answer kept, takes no more. One that is
// done with no kept answer takes its answer once and nothing else, so it never reads as a write that may be sent.
func (op *Operation) Take(outcome Outcome) error {
	answers := op.Status == OpDone && op.Answer == nil && outcome.Status == OpDone && outcome.Answer != nil
	if (op.Status == OpDone || op.Status == OpFailed) && !answers {
		return fmt.Errorf("operation %s: %w", op.ID, ErrSettled)
	}
	op.Status = outcome.Status
	if outcome.Answer != nil {
		op.Answer, op.Facts = bytes.Clone(outcome.Answer), outcome.Facts
	}
	return nil
}

// Outcome is a new status for an operation, with the answer to keep when it is done.
type Outcome struct {
	Status string          `json:"status"`
	Answer json.RawMessage `json:"answer,omitempty"`
	Facts  *AnswerFacts    `json:"facts,omitempty"`
}

// SettledOperation is the refusal of a new attempt of an operation already done. It matches ErrSettled and carries the
// operation, with its kept answer.
type SettledOperation struct{ Operation Operation }

func (e *SettledOperation) Error() string {
	return "operation " + e.Operation.ID + ": " + ErrSettled.Error()
}

// Is matches ErrSettled.
func (e *SettledOperation) Is(target error) bool { return target == ErrSettled }

// Approval is a request for people to answer, with one slot per approver. Agreed holds every approved change so far:
// laid over what was proposed, it gives the current values, and it survives the answers a later change voids. Revision
// counts those values: the store sets it and moves it on with every change to them, and every answer must name it.
// FailedSteps says why a false was not trusted (FR-52). It is for the person reading the request only: it sits outside
// Shows, Proposed and the digest, and nothing of it reaches the output or the worker. FalseNotTrusted says the same of
// the check in the plan, in one sentence. ExpiresAt is when the time to answer runs out, set once at creation: no
// answer at or after it counts and a reopen never moves it. An approval with no deadline has it zero. RemindAt and
// EscalateAt are set the same way from remindAfter and escalateAfter, and Reminded and Escalated say each was sent.
type Approval struct {
	ID        string   `json:"id"`
	RunID     string   `json:"runId"`
	Path      string   `json:"path"`
	Approvers []string `json:"approvers"`
	Count     int      `json:"count"`
	CanChange []string `json:"canChange,omitempty"`
	// ChangeKinds is the plan's text, start or end mark of a changeable field, by its canChange name.
	ChangeKinds map[string]string `json:"changeKinds,omitempty"`
	Status      string            `json:"status"`
	Shows       map[string]any    `json:"shows,omitempty"`
	Binds       string            `json:"binds,omitempty"`
	OperationID string            `json:"operationId,omitempty"`
	Digest      string            `json:"digest,omitempty"`
	Proposed    map[string]any    `json:"proposed,omitempty"`
	Agreed      map[string]any    `json:"agreed,omitempty"`
	Revision    int               `json:"revision"`
	Answers     []Answer          `json:"answers,omitempty"`
	Reopened    []string          `json:"reopened,omitempty"`
	FailedSteps []FailedStep      `json:"failedSteps,omitempty"`
	ExpiresAt   time.Time         `json:"expiresAt,omitzero"`
	RemindAt    time.Time         `json:"remindAt,omitzero"`
	EscalateAt  time.Time         `json:"escalateAt,omitzero"`
	Reminded    bool              `json:"reminded,omitempty"`
	Escalated   bool              `json:"escalated,omitempty"`
	// RemindAgainAt is when the second reminder comes due, zero when the plan gives none; RemindedAgain says it went.
	RemindAgainAt time.Time `json:"remindAgainAt,omitzero"`
	RemindedAgain bool      `json:"remindedAgain,omitempty"`
	// FalseNotTrusted is the reason the guard asked though the worker's condition answered false.
	FalseNotTrusted string `json:"falseNotTrusted,omitempty"`
}

// FailedStep is a step of the run that had failed when an approval was asked for.
type FailedStep struct {
	Path  string `json:"path"`
	Error string `json:"error"`
}

// Answer is one person's answer in one slot, to the revision of the values they saw. The name is recorded as given and
// marked unverified. At is when it came, stamped by the guard's clock: an approval with a deadline refuses an answer
// that names no time. A console answer under a sign-in keeps the verified person and the sign-in time it used.
type Answer struct {
	Slot       string         `json:"slot,omitempty"`
	By         string         `json:"by"`
	Unverified bool           `json:"unverified"`
	Revision   int            `json:"revision,omitempty"`
	Decision   string         `json:"decision"`
	Change     map[string]any `json:"change,omitempty"`
	Comment    string         `json:"comment,omitempty"`
	Via        string         `json:"via,omitempty"`
	At         time.Time      `json:"at,omitzero"`
	Person     string         `json:"person,omitempty"`
	SignedInAt time.Time      `json:"signedInAt,omitzero"`
}

// Message is one line of the local outbox.
type Message struct {
	RunID   string    `json:"runId"`
	Path    string    `json:"path"`
	Channel string    `json:"channel"`
	To      string    `json:"to,omitempty"`
	Text    string    `json:"text,omitempty"`
	Created time.Time `json:"created"`
}

// Repeat is the run a repeated call or delivery answers: who and where it came from (scope), the Idempotency-Key or
// delivery id (key), the digest of the body that started the run, and when the record is forgotten.
type Repeat struct {
	Scope   string
	Key     string
	Digest  string
	RunID   string
	Expires time.Time
}

// The states of an approval card, in the order a card moves through them. A card never moves back.
const (
	CardOpen     = "open"
	CardAnswered = "answered"
	CardExpired  = "expired"
	CardVoided   = "voided"
)

// Card is one approval card a channel posted: the connection and channel it went to, the channel's own reference of
// the message, opaque to the guard, the revision of the values it shows, its state, the nudges already posted in its
// thread, and the card that replaced it after a material edit. It never holds a token or a reply address.
type Card struct {
	ApprovalID string   `json:"approvalId"`
	Connection string   `json:"connection"`
	Channel    string   `json:"channel"`
	Ref        string   `json:"ref"`
	Revision   int      `json:"revision"`
	State      string   `json:"state"`
	Nudged     []string `json:"nudged,omitempty"`
	ReplacedBy string   `json:"replacedBy,omitempty"`
}

// Origin is what a run started on, recorded once at its creation: the digest of the release, the version of the
// function that ran it and the schema version of the store. All three are empty for a run that started where no
// release is named, as on a server.
type Origin struct {
	ReleaseDigest   string `json:"releaseDigest,omitempty"`
	FunctionVersion string `json:"functionVersion,omitempty"`
	SchemaVersion   int    `json:"schemaVersion,omitempty"`
}
