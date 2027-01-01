// Package options holds what an engine is built from: its store, workers, clock, connections and the seams of every
// part of the guard it reaches.
package options

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/engine/modelcall"
	"github.com/baori-ai/baori/runtime/internal/engine/runlock"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/engine/slice"
	"github.com/baori-ai/baori/runtime/internal/engine/slowtool"
	"github.com/baori-ai/baori/runtime/internal/engine/workerset"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/checkpoints"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// Options wires an engine.
type Options struct {
	Store  store.Store
	Worker seams.Worker
	// Workers holds every worker runs started on. Left empty, it holds Worker alone.
	Workers *workerset.Set[seams.Worker]
	Hub     *events.Hub
	Mode    string
	Clock   seams.Clock
	IDs     seams.IDs
	Logger  *slog.Logger
	// Connections is the compiled connections file. In live mode a tool step reaches only its connection's hosts,
	// and nil reaches nothing.
	Connections *connections.Table
	// Tools is the compiled connector tools. In live mode a connector tool runs only when this table holds it at the
	// step's access, and nil holds nothing.
	Tools *connections.Tools
	// Connector makes the call of a tool on an mcp connection in live mode. Nil calls nothing.
	Connector Connector
	// Models makes AI steps call their models. Nil answers every AI step with its fake.
	Models *modelcall.Models
	// Spend keeps each agent's month spend across runs and restarts. Nil enforces no month envelope.
	Spend store.Spend
	// SignIns is asked, on fakes only, before a connector tool step of a connection that belongs to the end user
	// calls the worker, so a person whose sign-in was withdrawn is refused at attempt 1. Nil refuses nobody.
	SignIns seams.SignIns
	// Channels shows approvals as answerable cards in the channels their via names. Nil shows none.
	Channels seams.Channels
	// Memory is the memory store the guard keeps for memory lines. Nil fails every memory line with a sentence.
	Memory *memorystep.Store
	// Knowledge is the knowledge store the guard searches for search lines. Nil fails every search with a sentence.
	Knowledge *knowledgestep.Store
	// Approvers finds the person a console answer's typed name names in approvers.json. Nil names nobody, so a console
	// answer then holds only a slot that names it.
	Approvers seams.People
	// Wakes arms the one-time wakes of an approval and of a run parked at its budget outside the guard. Nil arms
	// nothing, as a guard whose own loops keep the time.
	Wakes wakes.Scheduler
	// BranchWakes starts each branch of a parallel group in its own invocation, as the keyed branch wake
	// wakes.ForBranch names, as Lambda's async self-invoke of its own function does. Nil keeps every branch in this
	// process, as on a server.
	BranchWakes wakes.Invoker
	// WaitDeadlines arms and cancels the keyed wait-deadline wake (wakes.ForWaitDeadline) of a parked waitFor step,
	// as a server's in-process timer does. Nil arms it through Wakes.
	WaitDeadlines wakes.Scheduler
	// Tickets mints the ticket address of a slow tool's call on the front door. Nil gives its run no ticket.
	Tickets slowtool.Minter
	// Leases makes each run's lock take its store lease too, so two guard processes never drive one run. Nil keeps
	// the lock in this process.
	Leases *runlock.Leases
	// InvocationEnd is when the invocation this engine runs in ends, as guard wake is told; zero on a server, where a
	// run never splits for time.
	InvocationEnd time.Time
	// Slices is the slice policy: when a run hands over to the next invocation, how often a loop writes its
	// checkpoint and how many items of a loop run at once. Nil takes the plan's time profile on Dials, or Dials
	// alone. A cloud package (Egret's serverless package is one, and is not part of Baori) plugs in here. An in-order
	// loop gets one lane whatever the policy says.
	Slices slice.Policy
	// Dials are the host's pace, read from the slice policy file of the runtime image, for a run with no Slices. The
	// zero value is the default pace.
	Dials slice.Standard
	// StoreRoom says how many connections the store's pool has free, asked before every page of a loop. Nil, for a store
	// with no pool of its own, changes no lanes.
	StoreRoom func() slice.Room
	// Lanes is how a for each loop's lanes run: the policy's in item order (the zero value), one at a time, or
	// shuffled, as guard serve --lanes says.
	Lanes slice.Lanes
	// PageSize caps every page a loop reads: a list in hand, and a read tool that declares a page size field. Zero
	// caps nothing.
	PageSize int
	// Checkpoints keeps where each long loop got to, written in batches with its inner results. Nil writes no
	// checkpoint: every inner result is saved as it comes, and a resumed loop goes on by those.
	Checkpoints checkpoints.Book
	// RunFolders regenerates a run's index in its run folder as the run moves on. Nil keeps no run folder.
	RunFolders seams.RunFolders
	// Controls is Pause, Stop and Emergency stop, read at every choke point. Nil runs as with no control.
	Controls seams.Controls
	// Admit is asked before each run starts, as a test environment's run ceiling: an error refuses the run with its
	// sentence. Nil admits every run.
	Admit func() error
	// Settle is asked at the very start of each new run, before any check and before the run's plan is snapshotted.
	// It gives the plan the run takes, such as one with the applied settings laid over it. It must return a copy and
	// leave the plan it is given untouched. Nil plan and nil error keeps the plan as it is; an error refuses the run
	// with its sentence. A run already going keeps the plan it started with. Nil settles nothing.
	Settle func(*plan.Plan) (*plan.Plan, error)
	// AdmitPlan is asked last of the checks with the plan the run takes, after Admit, the control's start and Settle,
	// such as a licence check for store agents or a count of the day's runs: an error refuses the run with its
	// sentence. It gives what it spent on the run, such as the day's count it took, or nil when it spent nothing. Nil
	// admits every run.
	AdmitPlan func(*plan.Plan) (Spent, error)
	// Unadmit is handed back what AdmitPlan spent on a run that could then not be recorded, so exactly that count is
	// given back. It is never told of a run AdmitPlan spent nothing on. Nil gives nothing back.
	Unadmit func(Spent)
}

// Spent is what AdmitPlan spent on one run, handed back to Unadmit unchanged; the engine never reads it.
type Spent = any

// Connector makes the call of a tool on an mcp connection for the guard. An error that is a *connector.Failure is a
// stated failure; any other error leaves it unknown whether the server acted.
type Connector interface {
	Call(ctx context.Context, tool connections.Tool, input any) (any, error)
}

// Settled is the plan a new run takes: the plan Settle gives, or the plan as it is when Settle is nil or gives no
// plan. It runs before the run's plan is snapshotted, so new settings reach new runs only.
func (o *Options) Settled(p *plan.Plan) (*plan.Plan, error) {
	if o.Settle == nil {
		return p, nil
	}
	settled, err := o.Settle(p)
	if err != nil {
		return nil, err
	}
	if settled == nil {
		return p, nil
	}
	return settled, nil
}

// WorkerStatuses lists every worker with its live runs, a run being live while final says it is not.
func (o *Options) WorkerStatuses(final func(string) bool) ([]workerset.Status, error) {
	runs, err := o.Store.Runs("")
	if err != nil {
		return nil, fmt.Errorf("listing the runs: %w", err)
	}
	return o.Workers.StatusesOf(runs, final), nil
}

// Spending is AdmitPlan as an admission asks it, keeping what AdmitPlan spent on the run in spent; nil when AdmitPlan
// is unset.
func (o *Options) Spending(spent *Spent) func(*plan.Plan) error {
	admit := o.AdmitPlan
	if admit == nil {
		return nil
	}
	return func(p *plan.Plan) (err error) {
		*spent, err = admit(p)
		return err
	}
}

// Unadmitted hands Unadmit, when it is set, what AdmitPlan spent on a run that could not be recorded; nil spent is
// nothing to give back.
func (o *Options) Unadmitted(spent Spent) {
	if o.Unadmit != nil && spent != nil {
		o.Unadmit(spent)
	}
}
