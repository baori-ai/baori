// Package learning is Momo's shared types and the interfaces the learner reaches the run database, the ticket
// connection, the licence and the switches through. It holds no logic: signals, lessons, apply, briefs, tickets, the
// health report, the licence check and the switch live in their own packages and build against this one.
package learning

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// GrantMomo is the grant in the permission snapshot that lets Momo run.
const GrantMomo = "module.momo"

// Connection is the built-in connection Momo reaches the run database through.
const Connection = "baori"

// SignalKind is a kind of surprise in a run.
type SignalKind string

// The nine kinds of signal.
const (
	SignalFailure         SignalKind = "failure"
	SignalHandOver        SignalKind = "hand-over"
	SignalFallback        SignalKind = "fallback"
	SignalApproverChanged SignalKind = "approver-changed"
	SignalFailedCheck     SignalKind = "failed-check"
	SignalCostAnomaly     SignalKind = "cost-anomaly"
	SignalSpeedAnomaly    SignalKind = "speed-anomaly"
	SignalOutOfScope      SignalKind = "out-of-scope"
	SignalTeach           SignalKind = "teach"
)

// Signal is one surprise in one run.
type Signal struct {
	Agent string
	Kind  SignalKind
	Run   string
	Step  string
	Code  string
	At    time.Time
	Value float64
}

// Issue is signals of one kind grouped under a name.
type Issue struct {
	Agent string
	Name  string
	Kind  SignalKind
	Runs  []string
	Count int
}

// RoleCount is a role and how many different people in it took part, never who.
type RoleCount struct {
	Role   string `json:"role"`
	People int    `json:"people"`
}

// Evidence is why a lesson holds: a reason, a rationale, the runs, the roles with counts and numbers. It has no field
// that can hold a person.
type Evidence struct {
	Reason    string             `json:"reason"`
	Rationale string             `json:"rationale"`
	Runs      []string           `json:"runs"`
	Roles     []RoleCount        `json:"roles"`
	Data      map[string]float64 `json:"data"`
}

// Kind is what a lesson changes.
type Kind string

// The kinds of lesson.
const (
	KindKnowledge     Kind = "knowledge"
	KindMemory        Kind = "memory"
	KindSkill         Kind = "skill"
	KindPrompt        Kind = "prompt"
	KindRule          Kind = "rule"
	KindSetup         Kind = "setup"
	KindEval          Kind = "eval"
	KindContradiction Kind = "contradiction"
	KindDuplicate     Kind = "duplicate"
	KindAIStepToRule  Kind = "ai-step-to-rule"
	KindImprove       Kind = "improve"
	KindCreate        Kind = "create"
	KindRemove        Kind = "remove"
	KindMergeSplit    Kind = "merge-split"
)

// Path is how a lesson leaves: as data the guard writes, or as a ticket.
type Path string

// The two paths.
const (
	PathData   Path = "data"
	PathTicket Path = "ticket"
)

// State is where a lesson stands.
type State string

// The states of a lesson. Proposed, waiting and approved hold a proposal open; refused and applied are final.
const (
	StateProposed    State = "proposed"
	StateWaiting     State = "waiting"
	StateApproved    State = "approved"
	StateApplied     State = "applied"
	StateRefused     State = "refused"
	StateNotAnswered State = "not-answered"
	StateShipped     State = "shipped"
	StateProven      State = "proven"
	StateFailed      State = "failed"
)

// Measure is the number a lesson expects to move.
type Measure string

// The measures.
const (
	MeasureWorks   Measure = "works"
	MeasureCosts   Measure = "costs"
	MeasureSafe    Measure = "safe"
	MeasureSuccess Measure = "success"
)

// Lesson is one thing Momo learned, with its evidence and confidence.
type Lesson struct {
	ID           string
	Agent        string
	AgentVersion string
	Kind         Kind
	Path         Path
	Text         string
	Target       string
	Evidence     Evidence
	Expects      Measure
	Confidence   float64
	Fingerprint  string
	State        State
	Approval     string
	Run          string
	Proof        *Proof
	Created      time.Time
	Updated      time.Time
}

// Proof is a replay of a lesson: whether it passed, the exposing and kept cases, and the exact difference.
type Proof struct {
	Passed   bool
	Exposing []CaseResult
	Kept     []CaseResult
	Diff     string
}

// The two sorts of case.
const (
	SortKept     = "kept"
	SortExposing = "exposing"
)

// Case is one run kept to replay: a good run kept, or the run that exposed a lesson.
type Case struct {
	Agent   string
	Run     string
	Sort    string
	Input   json.RawMessage
	Answers json.RawMessage
	Output  json.RawMessage
}

// CaseResult is one case replayed: its output before and after, and whether it passed.
type CaseResult struct {
	Run    string
	Before json.RawMessage
	After  json.RawMessage
	Passed bool
}

// Numbers is one agent's weekly row: runs, how many ended well, cost, guard checks passed and signals by kind.
type Numbers struct {
	Agent       string
	Week        string
	Runs        int
	Succeeded   int
	GuardPassed int
	CostMicros  int64
	Signals     map[SignalKind]int
	Partial     bool
}

// Refusal is a lesson a person refused, kept by its fingerprint so it is never proposed again.
type Refusal struct {
	Lesson      string
	Agent       string
	Fingerprint string
	Reason      string
	At          time.Time
}

// The states of a ticket.
const (
	TicketPending = "pending"
	TicketCreated = "created"
	TicketShipped = "shipped"
)

// Ticket is the one ticket of an agent change lesson.
type Ticket struct {
	Lesson     string
	Connection string
	Key        string
	URL        string
	State      string
	Attempts   int
}

// Brief is the one record that renders both the ticket and the Claude Code brief of an agent change lesson.
type Brief struct {
	Lesson       string
	Agent        string
	AgentVersion string
	Title        string
	Change       string
	Why          string
	Evidence     Evidence
	Cases        []Case
	Acceptance   []string
}

// The reasons of a grant.
const (
	GrantGranted          = "granted"
	GrantDev              = "dev"
	GrantNoGrant          = "no-grant"
	GrantSnapshotUnsigned = "snapshot-unsigned"
	GrantSnapshotExpired  = "snapshot-expired"
)

// Grant says whether Momo may run, and why.
type Grant struct {
	Allowed bool
	Reason  string
}

// EveryAgent is the switch agent that means every agent.
const EveryAgent = "*"

// Switch is Momo switched on or off for one agent, or for every agent.
type Switch struct {
	Agent string
	On    bool
	By    string
	At    time.Time
}

// RunSource is how Momo reads finished runs, implemented only over store.Store SearchRuns, LoadRun and RunCodes.
type RunSource interface {
	Finished(ctx context.Context, agent string, since time.Time, cursor string) (store.RunPage, error)
	Load(ctx context.Context, run string) (store.Run, []store.StepResult, error)
	Codes(ctx context.Context, agents []string) ([]store.CodeCount, error)
}

// LessonStore keeps lessons, refused fingerprints, weekly numbers and scan cursors, each by tenant.
type LessonStore interface {
	// Save keeps a lesson by its id; a second lesson of an open fingerprint is ErrOpenProposal.
	Save(ctx context.Context, tenant string, l Lesson) error
	Lesson(ctx context.Context, tenant, id string) (Lesson, bool, error)
	// Open gives an agent's lessons whose proposal is still open, oldest first.
	Open(ctx context.Context, tenant, agent string) ([]Lesson, error)
	// SetState moves a lesson from one state to another only while it is in from, and says whether it moved.
	SetState(ctx context.Context, tenant, id string, from, to State) (bool, error)
	Refused(ctx context.Context, tenant, fingerprint string) (bool, error)
	Refuse(ctx context.Context, tenant string, r Refusal) error
	// SaveNumbers keeps an agent's weekly row, replacing the row of the same week.
	SaveNumbers(ctx context.Context, tenant string, n Numbers) error
	// Numbers gives an agent's last weekly rows, newest first, at most weeks.
	Numbers(ctx context.Context, tenant, agent string, weeks int) ([]Numbers, error)
	// Cursor gives where an agent's last scan stopped; an empty cursor and a zero time when none ran.
	Cursor(ctx context.Context, tenant, agent string) (string, time.Time, error)
	SaveCursor(ctx context.Context, tenant, agent, cursor string, since time.Time) error
}

// CaseStore keeps the kept and exposing cases.
type CaseStore interface {
	// Keep keeps a case, replacing the case of the same agent, run and sort.
	Keep(ctx context.Context, tenant string, c Case) error
	// Cases gives an agent's cases of one sort, newest first, at most limit.
	Cases(ctx context.Context, tenant, agent, sort string, limit int) ([]Case, error)
}

// TicketSender sends the one ticket of a lesson through the ticket connection.
type TicketSender interface {
	Find(ctx context.Context, lesson string) (Ticket, bool, error)
	Create(ctx context.Context, b Brief) (Ticket, error)
}

// Entitlement says whether Momo may run now.
type Entitlement interface {
	Momo(ctx context.Context, now time.Time) Grant
}

// Switches keeps the Momo switches by tenant.
type Switches interface {
	// Get gives the agent's own switch, else the switch of every agent, else off.
	Get(ctx context.Context, tenant, agent string) (Switch, error)
	Set(ctx context.Context, tenant string, s Switch) error
}

// The errors of the learner.
var (
	ErrNamesAPerson  = errors.New("the lesson names or counts a person")
	ErrWidens        = errors.New("the lesson widens a permission, budget or threshold, or lowers a threshold")
	ErrRefusedBefore = errors.New("a person refused this lesson before")
	ErrOpenProposal  = errors.New("this lesson already has an open proposal")
	ErrNotEntitled   = errors.New("not entitled: the permission snapshot does not let Momo run")
	ErrBudgetSpent   = errors.New("the budget share of Momo is spent")
	ErrSwitchedOff   = errors.New("switched off: Momo does not run for this agent")
)
