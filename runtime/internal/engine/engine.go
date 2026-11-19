// Package engine is the pure interpreter of a plan. It never evaluates user code: mappings, conditions, outputs, tool
// and code bodies and AI fakes are asked of the worker, and everything a run needs to continue lives in the store.
package engine

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/check"
	"github.com/baori-ai/baori/runtime/internal/engine/control"
	"github.com/baori-ai/baori/runtime/internal/engine/drivers"
	"github.com/baori-ai/baori/runtime/internal/engine/hidden"
	"github.com/baori-ai/baori/runtime/internal/engine/inputcheck"
	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/engine/listening"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/engine/modelmode"
	"github.com/baori-ai/baori/runtime/internal/engine/runlock"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/engine/slice"
	"github.com/baori-ai/baori/runtime/internal/engine/slowtool"
	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine/modelcall"
	"github.com/baori-ai/baori/runtime/internal/engine/workerset"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/checkpoints"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// The modes a guard runs in.
const (
	ModeFakes = "fakes"
	ModeLive  = "live"
)

// ErrRefused marks a plan this guard will not run.
var ErrRefused = errors.New("the plan is refused")

// ErrInput marks a run input or event payload that does not match its schema.
var ErrInput = inputcheck.ErrInput

// Worker is everything the engine asks of the agent's own code; see seams.Worker.
type Worker = seams.Worker

// Clock is the seam for reading and spending time.
type Clock = seams.Clock

// IDs is the seam for random ids; it gives a number of random bytes as hex.
type IDs = seams.IDs

// Workers is every worker the guard has started runs on, by generation.
type Workers = workerset.Set[Worker]

// WorkerStatus is one worker as GET /api/workers shows it.
type WorkerStatus = workerset.Status

// NewWorkers returns a set holding one worker, generation zero.
func NewWorkers(address string, first Worker) *Workers {
	return workerset.New(address, first)
}

// Options wires an engine.
type Options struct {
	Store  store.Store
	Worker Worker
	// Workers holds every worker runs started on. Left empty, it holds Worker alone.
	Workers *Workers
	Hub     *events.Hub
	Mode    string
	Clock   Clock
	IDs     IDs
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
	Models *Models
	// Spend keeps each agent's month spend across runs and restarts. Nil enforces no month envelope.
	Spend store.Spend
	// Channels shows approvals as answerable cards in the channels their via names. Nil shows none.
	Channels Channels
	// Memory is the memory store the guard keeps for memory lines. Nil fails every memory line with a sentence.
	Memory *memorystep.Store
	// Knowledge is the knowledge store the guard searches for search lines. Nil fails every search with a sentence.
	Knowledge *knowledgestep.Store
	// Approvers finds the person a console answer's typed name names in approvers.json. Nil names nobody, so a console
	// answer then holds only a slot that names it.
	Approvers People
	// Wakes arms the one-time wakes of an approval and of a run parked at its budget outside the guard. Nil arms
	// nothing, as a guard whose own loops keep the time.
	Wakes wakes.Scheduler
	// Tickets mints the ticket address of a slow tool's call on the front door. Nil gives its run no ticket.
	Tickets slowtool.Minter
	// Leases makes each run's lock take its store lease too, so two guard processes never drive one run. Nil keeps
	// the lock in this process.
	Leases *runlock.Leases
	// InvocationEnd is when the invocation this engine runs in ends, as guard wake is told; zero on a server, where a
	// run never splits for time.
	InvocationEnd time.Time
	// Slices is the slice policy: when a run hands over to the next invocation, how often a loop writes its
	// checkpoint and how many items of a loop run at once. Nil takes the plan's time profile, or the default of one
	// process run to the end. A cloud package (Egret's serverless package is one, and is not part of Baori) plugs in
	// here. An in-order loop gets one lane whatever the policy says.
	Slices slice.Policy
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
}

// People finds an approver identity by its name.
type People = seams.People

// Holders is what People may also do: list each person holding a role with their user id on each channel connection.
type Holders = seams.Holders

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

// Channels is the outbound seam to approval channels; see seams.Channels.
type Channels = seams.Channels

// ChannelNote is one thing that happened to an approval, with what a card needs to show it.
type ChannelNote = seams.ChannelNote

// CardSent is what a channel did with a card.
type CardSent = seams.CardSent

// Models is what a guard with live models calls; see modelcall.Models.
type Models = modelcall.Models

// Engine runs plans. Each run is driven by a goroutine the engine owns; Close stops them and waits.
type Engine struct {
	options Options
	spawn   func(func(context.Context))
	cancel  context.CancelFunc
	owner   *drivers.Set
	runs    *runlock.Set
	board   listening.Board
	kinds   map[string]kind
	schemas inputcheck.Compiled
	sweeps  slowtool.Sweeps
	control control.Gate
	// callers holds the runs a caller waits for in their first drive, which run AI steps live (modelmode.ReasonCaller).
	callers modelmode.Callers
	// started is when this engine, and so this invocation, started.
	started time.Time
	// others drives the runs another part of the guard owns, such as knowledge syncs; nil hands none off.
	others atomic.Pointer[Others]
}

// Others drives a run found running that another part of the guard owns, such as a knowledge sync's, and says whether
// it was one; the engine then leaves it alone.
type Others func(ctx context.Context, run store.Run) bool

// HandOff gives the engine the part of the guard that resumes the runs it owns. Call it before ResumeLapsed.
func (e *Engine) HandOff(others Others) {
	e.others.Store(&others)
}

// handedOff gives a run another part of the guard owns to it, and says whether it did.
func (e *Engine) handedOff(ctx context.Context, runID string) bool {
	others := e.others.Load()
	if others == nil {
		return false
	}
	run, _, err := e.options.Store.LoadRun(runID)
	return err == nil && !finalStatus(run.Status) && (*others)(ctx, run)
}

// New returns an engine with the narrower default for every option left empty.
func New(options Options) *Engine {
	ctx, cancel := context.WithCancel(context.Background())
	e := &Engine{
		options: withDefaults(options), cancel: cancel, owner: drivers.New(),
		kinds: withHandOver(kindTable()), control: control.New(options.Controls),
	}
	e.started = e.options.Clock.Now()
	e.spawn = func(work func(context.Context)) {
		e.owner.Go(func() { work(ctx) })
	}
	e.runs = runlock.New(e.owner.Go).Within(ctx).Leased(options.Leases)
	e.options.Store = e.runs.Guard(e.options.Store)
	return e
}

func withDefaults(filled Options) Options {
	if filled.Workers == nil {
		filled.Workers = NewWorkers("", filled.Worker)
	}
	filled.Mode = cmp.Or(filled.Mode, ModeFakes)
	filled.Clock = cmp.Or[Clock](filled.Clock, scheduler.SystemClock{})
	filled.IDs = cmp.Or[IDs](filled.IDs, stepplan.RandomIDs{})
	filled.Logger = cmp.Or(filled.Logger, slog.Default())
	return filled
}

// Wait blocks until no run is being driven: each one has finished or is paused in the store.
func (e *Engine) Wait() { e.owner.Wait() }

// Close cancels every run being driven and waits for them to stop.
func (e *Engine) Close() {
	e.cancel()
	e.owner.Wait()
	if e.options.Channels != nil {
		e.options.Channels.Close()
	}
}

// arm arms wakes of what is already in the store, apart from the run's drive, and never fails the run.
func (e *Engine) arm(owner slog.Attr, found ...wakes.Wake) {
	if e.options.Wakes != nil && len(found) > 0 {
		arming := wakes.Arming{Scheduler: e.options.Wakes, Sleep: e.options.Clock.Sleep, Logger: e.options.Logger}
		e.spawn(func(ctx context.Context) { arming.Arm(ctx, owner, found...) })
	}
}

// armParked arms the wake that stops a run parked at its budget once the park setting's wait has passed.
func (r *runner) armParked() {
	if r.parked {
		r.e.arm(slog.String("runId", r.run.ID), wakes.ForPark(r.run.ID, r.run.ParkedAt.Add(r.top.Budget.Park.Wait.Value)))
	}
}

// Check refuses a plan this guard cannot run, before any step runs, with a sentence that names the step.
func (e *Engine) Check(p *plan.Plan) error {
	guard := check.Guard{Known: func(kind string) bool { _, known := e.kinds[kind]; return known }}
	if e.options.Mode == ModeLive {
		guard.Live = &check.Live{Models: e.options.Models != nil, Memory: e.options.Memory, Tools: e.options.Tools}
	}
	if err := guard.Plan(p); err != nil {
		return fmt.Errorf("%w: %w", ErrRefused, err)
	}
	return conditionalGroupBinding(p)
}

// StartRequest says what to run.
type StartRequest struct {
	Plan     *plan.Plan
	Input    any
	ThreadID string
	Entry    string
	Actor    events.Actor
	// Waiting says a caller waits for the run's answer, so its AI steps run live rather than park on a callback.
	Waiting bool
}

// admit checks the controls, the plan and the input, and gives whether the run starts queued and its plan encoded.
func (e *Engine) admit(req StartRequest) (bool, []byte, error) {
	if err := e.control.AtOnce(); err != nil {
		return false, nil, err
	}
	if err := e.Check(req.Plan); err != nil {
		return false, nil, err
	}
	if err := e.checkCompiled(req.Plan.Input, req.Input); err != nil {
		return false, nil, err
	}
	queued, err := e.control.Start()
	if err != nil {
		return false, nil, err
	}
	data, err := json.Marshal(req.Plan)
	if err != nil {
		return false, nil, fmt.Errorf("encoding the plan of %s: %w", req.Plan.Agent, err)
	}
	return queued, data, nil
}

// Start checks the plan and the input, records the run and starts driving it. It returns the run id at once.
func (e *Engine) Start(req StartRequest) (string, error) {
	queued, data, err := e.admit(req)
	if err != nil {
		return "", err
	}
	run := stepplan.NewRun(e.options.IDs.Hex, stepplan.Fresh{
		Agent: req.Plan.Agent, Thread: req.ThreadID, Mode: e.options.Mode, Entry: req.Entry, Queued: queued,
		Input: req.Input, Plan: data, Created: e.options.Clock.Now(), Worker: e.options.Workers.Current(),
		Actor: req.Actor.OrNone(),
	})
	if queued {
		defer e.runs.Lock(run.ID)()
	}
	if err := e.options.Store.CreateRun(run); err != nil {
		return "", fmt.Errorf("recording the run: %w", err)
	}
	e.callers.Hold(run.ID, req.Waiting)
	r := &runner{e: e, run: run, top: req.Plan, saved: map[string]store.StepResult{}}
	r.hidden = hidden.New(req.Plan, e.options.Memory.SubjectKey(), req.Input)
	r.append(events.Event{
		Type: events.TypeRunStarted, ThreadID: run.ThreadID, Agent: req.Plan.Agent, Version: req.Plan.Version,
		Mode: run.Mode, Entry: req.Entry, Actor: &run.Actor, Input: req.Plan.Started(req.Input),
	}, r.rootTrace())
	if err := r.failed(); err != nil {
		return "", err
	}
	if !queued {
		e.resume(run.ID)
	}
	return run.ID, nil
}

func (e *Engine) resume(runID string) {
	e.spawn(func(ctx context.Context) {
		if e.handedOff(ctx, runID) {
			return
		}
		e.drive(ctx, runID)
		e.callers.Drop(runID)
		e.failedLater(runID, "a held ticket answer could not be given to its run", e.answering().Redeliver(runID))
	})
}

// failureFlow is a failure that came from no step's result, such as asking for an agent's output. It carries the same
// mark as failureOf: the mark only ranks endings inside a group, so a run's own cancel stays a failed run.
func failureFlow(err error) flow {
	failed := flow{kind: flowFail, message: err.Error(), cutOff: errors.Is(err, context.Canceled)}
	if errors.Is(err, wire.ErrUnreachable) {
		failed.code = codeWorker
	}
	return failed
}

// expireTickets is the sweep's turn at a waiting run whose ticket deadline passed, or whose deadline is not known yet
// as it parked before runs kept one. Under the run's lock it reloads the run and fails each step whose deadline passed
// with no answer kept for its attempt, then resumes the run so its failure handling decides; a run with none due only
// has its deadline written. A run this process is busy with is left to a later sweep, which then takes the runs with
// no deadline written again.
func (e *Engine) expireTickets(runID string, now time.Time) error {
	if e.runs.Busy(runID) {
		e.sweeps.Again()
		return nil
	}
	defer e.runs.Lock(runID)()
	r, err := e.load(runID)
	if err != nil || r.run.Status != store.RunWaiting {
		return err
	}
	e.reminders().FireDue(r.run, r.savedSteps(), now, r.save)
	answers, err := e.options.Store.TicketAnswers(runID)
	if err != nil {
		return fmt.Errorf("reading the ticket answers of run %s: %w", runID, err)
	}
	due := slowtool.Due(r.savedSteps(), answers, now)
	for _, res := range due {
		a := r.atPath(res.Path, res)
		r.custom(a, events.NameWaitEnded, map[string]any{keyStep: refAt(a, res.Attempt), keyEvent: res.Awaiting})
		r.complete(a, slowtool.Expire(a.step, res))
	}
	if len(due) == 0 {
		if deadline := r.ticketDeadline(store.RunWaiting); !deadline.Equal(r.run.Deadline) {
			r.setStatus(store.RunWaiting)
		}
		return r.failed()
	}
	if err = r.failed(); err == nil {
		e.resume(runID)
	}
	return err
}

// controlled stops or holds a run at its checkpoint, between steps, as the control in force rules.
func (r *runner) controlled(verdict seams.Verdict) flow {
	if r.e.acting().Checkpoint(acting{r}, verdict) {
		return flow{kind: flowPause, status: store.RunHeld}
	}
	return flow{kind: flowStop, message: r.run.Reason}
}

// Act brings one waiting, parked, queued or held run in line with a control, under the run's lock.
func (e *Engine) Act(runID string, verdict seams.Verdict) error {
	unlock := e.runs.Lock(runID)
	r, err := e.load(runID)
	if err != nil {
		unlock()
		return err
	}
	moved := e.acting().Move(acting{r}, verdict)
	unlock()
	return errors.Join(moved.Err, r.failed(), moved.GoOn(e.resume, e.answering().Redeliver))
}

// ResumeLapsed resumes every running run no guard process drives, from its record, gives every waiting run its kept
// ticket answers again, and finishes what a control left, such as runs queued for later with no control in force.
// Guard start, serve and wake all call it.
func (e *Engine) ResumeLapsed() error {
	return errors.Join(e.Effects().Sweep(), e.answering().Resume())
}

// Effects brings waiting, parked, queued and held runs in line with the control in force, and releases or cancels held
// runs.
func (e *Engine) Effects() control.Parked {
	return control.Parked{Gate: e.control, Store: e.options.Store, Runs: e, Now: e.options.Clock.Now, Claim: e.runs.Claim}
}

func (e *Engine) acting() control.Acting {
	return control.Acting{Store: e.options.Store, Now: e.options.Clock.Now, Arm: e.arm}
}

// acting is a run as a control moves it under its lock.
type acting struct{ r *runner }

func (a acting) Record() *store.Run        { return &a.r.run }
func (a acting) Saved() []store.StepResult { return a.r.savedSteps() }
func (a acting) SetStatus(status string)   { a.r.setStatus(status) }
func (a acting) End(reason string) {
	a.r.e.Callbacks().Ended(context.Background(), a.r.savedSteps(), a.r.e.options.Logger, a.r.save)
	a.r.endWithOutcome(flow{kind: flowStop, message: reason}, nil)
}

func (a acting) Applied(v map[string]any) {
	a.r.append(events.Custom(events.NameControlApplied, v), a.r.rootTrace())
}

func (a acting) Thawed(thawed control.Thawed) {
	a.r.mu.Lock()
	for _, res := range thawed.Steps {
		a.r.saved[res.Path] = res
	}
	a.r.mu.Unlock()
}
