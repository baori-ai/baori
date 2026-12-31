// Package seams holds the driver seams an engine is wired with: the worker, the clock, ids, people and approval
// channels. The engine names each under its own name, so its callers see no change.
package seams

import (
	"context"
	"time"

	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// Worker is everything the engine asks of the agent's own code. It is a driver seam: internal/worker's HTTP client
// satisfies it, and the tests use a recording stub.
type Worker interface {
	Map(ctx context.Context, req wire.MapRequest) (wire.MapResponse, error)
	Execute(ctx context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error)
	Condition(ctx context.Context, req wire.ConditionRequest) (wire.ConditionResponse, error)
	Output(ctx context.Context, req wire.OutputRequest) (wire.OutputResponse, error)
	Fake(ctx context.Context, req wire.FakeRequest) (wire.FakeResponse, error)
	Reconcile(ctx context.Context, req wire.ReconcileRequest) (wire.ReconcileResponse, error)
	Report(ctx context.Context, req wire.ReportRequest) (wire.ReportResponse, error)
}

// Clock is the seam for reading and spending time.
type Clock interface {
	Now() time.Time
	Sleep(ctx context.Context, d time.Duration) error
}

// IDs is the seam for random ids; it gives a number of random bytes as hex.
type IDs interface {
	Hex(size int) string
}

// People finds an approver identity by its name.
type People interface {
	Person(name string) (approvers.Identity, bool, error)
}

// Holders is what People may also do: list each person holding a role with their user id on each channel connection,
// so a gate's hand-over reaches the team's people. People that cannot list tell nobody.
type Holders interface {
	Holding(role string) (map[string]map[string]string, error)
}

// SignIns is the guard's hosted sign-in as a fakes run consults it, a driver seam: internal/signin satisfies it. Held
// gives the sentence that refuses a connector call of the connection for the person a run carries, as a sign-in
// withdrawn on fakes does, and nil when the call may go on.
type SignIns interface {
	Held(connection, tenant, actor string) error
}

// Channels is the outbound seam to approval channels, a driver seam: internal/channels satisfies it. The engine tells
// it what happened to an approval under the run's lock and never waits on a channel: Send returns at once, and the
// engine writes notify.sent for each card the report names, under the run's lock again. It never asks a channel for a
// decision; answers come back through AnswerVerified.
type Channels interface {
	Send(note ChannelNote, report func([]CardSent))
	// Holds says a via key names one of its connections, which then shows a card and is no outbox target.
	Holds(connection string) bool
	// Close stops what is in flight and waits for it. The engine closes its channels when it closes.
	Close()
}

// ChannelNote is one thing that happened to an approval, with what a card needs to show it.
type ChannelNote struct {
	Kind     string
	Approval store.Approval
	Agent    string
	Title    string
	Risk     string
	Via      map[string]any
}

// CardSent is what a channel did with a card: the connection and channel, the card state or nudge, the channel's own
// reference of the message, and the reason code when it failed.
type CardSent struct {
	Connection string
	To         string
	Card       string
	Thread     string
	Reason     string
}

// RunFolders is told each time a run's record moves on, at every step end and every loop checkpoint, after the run
// database kept it, so it regenerates the run's INDEX.md from that record (B20).
type RunFolders interface {
	Moved(ctx context.Context, runID string) error
}

// The notes the engine gives approval channels.
const (
	NoteRequested = "requested"
	NoteAnswered  = "answered"
	NoteReopened  = "reopened"
	NoteExpired   = "expired"
	NoteReminded  = "reminded"
	NoteEscalated = "escalated"
	// NoteHandedOver tells one person a gate handed its run to a team they belong to; it carries no approval.
	NoteHandedOver = "handedOver"
)
