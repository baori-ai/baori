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

	"github.com/baori-ai/baori/runtime/internal/engine/admitted"
	"github.com/baori-ai/baori/runtime/internal/engine/check"
	"github.com/baori-ai/baori/runtime/internal/engine/control"
	"github.com/baori-ai/baori/runtime/internal/engine/drivers"
	"github.com/baori-ai/baori/runtime/internal/engine/hidden"
	"github.com/baori-ai/baori/runtime/internal/engine/inputcheck"
	"github.com/baori-ai/baori/runtime/internal/engine/listening"
	"github.com/baori-ai/baori/runtime/internal/engine/modelcall"
	"github.com/baori-ai/baori/runtime/internal/engine/modelmode"
	"github.com/baori-ai/baori/runtime/internal/engine/options"
	"github.com/baori-ai/baori/runtime/internal/engine/runlock"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/engine/slowtool"
	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/engine/workerset"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// The modes a guard runs in.
const ModeFakes, ModeLive = "fakes", "live"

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

// Options is what an engine is built from.
type Options = options.Options

// Connector calls connector tools in live mode.
type Connector = options.Connector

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
	// stopping is set once Close began: a run cut off by it writes nothing more and resumes at the next start.
	stopping atomic.Bool
	// resumedAt is when the expiry sweep last looked for running runs whose lease lapsed, in Unix nanoseconds.
	resumedAt atomic.Int64
}

// Others drives a run found running that another part of the guard owns, such as a knowledge sync's, and says whether
// it was one; the engine then leaves it alone.
type Others func(ctx context.Context, run store.Run) bool

// HandOff gives the engine the part of the guard that resumes the runs it owns. Call it before ResumeLapsed.
func (e *Engine) HandOff(others Others) {
	e.others.Store(&others)
}

// open loads a run as branchrun and waitdue reach it.
func (e *Engine) open(runID string) (acting, error) {
	r, err := e.load(runID)
	return acting{r}, err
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
	e.resumedAt.Store(e.started.UnixNano())
	e.spawn = func(work func(context.Context)) {
		e.owner.Go(func() { work(ctx) })
	}
	e.runs = runlock.New(e.owner.Go).Within(ctx).Leased(options.Leases)
	e.options.Store = stopGuarded{Store: e.runs.Guard(e.options.Store), stopping: &e.stopping}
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

// Close stops driving every run and waits for the drives to end. A run cut off by it is left running, as its record
// stood, with its lease freed, so the next start resumes it as the same run (P3-06).
func (e *Engine) Close() {
	e.stopping.Store(true)
	e.cancel()
	e.owner.Wait()
	if e.options.Channels != nil {
		e.options.Channels.Close()
	}
}

// shutDown tells whether a drive ended because the engine itself is stopping, rather than for the run's own reason.
func (e *Engine) shutDown(ctx context.Context) bool {
	return e.stopping.Load() && ctx.Err() != nil
}

// stopGuarded refuses every step, status and event write, every new operation and every operation settling, once the
// engine is stopping, so a clean stop leaves each run as a crash at that moment would: running, to be resumed from its
// record. An operation stays sent while its step result is refused, so the restart reconciles it and never sends the
// write again under a new id (INV-5).
type stopGuarded struct {
	store.Store
	stopping *atomic.Bool
}

// errStopping marks a write refused because the engine is stopping.
var errStopping = errors.New("the guard is stopping, so the run is left to resume at the next start")

func (g stopGuarded) refused() error {
	if g.stopping.Load() {
		return errStopping
	}
	return nil
}

func (g stopGuarded) SaveStep(runID, path string, res store.StepResult) error {
	if err := g.refused(); err != nil {
		return err
	}
	return g.Store.SaveStep(runID, path, res)
}

func (g stopGuarded) UpdateRun(run store.Run) error {
	if err := g.refused(); err != nil {
		return err
	}
	return g.Store.UpdateRun(run)
}

func (g stopGuarded) AppendEvent(runID string, e store.Event) (int, error) {
	if err := g.refused(); err != nil {
		return 0, err
	}
	return g.Store.AppendEvent(runID, e)
}

func (g stopGuarded) UpdateOperation(id string, outcome store.Outcome) error {
	if err := g.refused(); err != nil {
		return err
	}
	return g.Store.UpdateOperation(id, outcome)
}

func (g stopGuarded) CreateOperation(op store.Operation) error {
	if err := g.refused(); err != nil {
		return err
	}
	return g.Store.CreateOperation(op)
}

// Workers lists every worker with its live runs. Running, waiting and parked runs all hold their worker.
func (e *Engine) Workers() ([]WorkerStatus, error) {
	runs, err := e.options.Store.Runs("")
	if err != nil {
		return nil, fmt.Errorf("listing the runs: %w", err)
	}
	return e.options.Workers.StatusesOf(runs, stepplan.Final), nil
}

// AddWorker makes a new worker current for every run started from now on.
func (e *Engine) AddWorker(address string, worker Worker) int {
	return e.options.Workers.Add(address, worker)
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
	// Deliver is the declared delivery address name the caller picked with Baori-Deliver-To, empty for none. The
	// caller has checked it against the entries table; Start records it on the run as Run.Delivery.
	Deliver string
}

// admission is what a new run is checked against before it is recorded.
func (e *Engine) admission() admitted.Admission {
	return admitted.Admission{Gate: e.control, Check: e.Check, Input: e.checkCompiled, Admit: e.options.Admit}
}

// Start checks the plan and the input, records the run and starts driving it. It returns the run id at once.
func (e *Engine) Start(req StartRequest) (string, error) {
	queued, data, err := e.admission().Run(req.Plan, req.Input)
	if err != nil {
		return "", err
	}
	run := stepplan.NewRun(e.options.IDs.Hex, stepplan.Fresh{
		Agent: req.Plan.Agent, Thread: req.ThreadID, Mode: e.options.Mode, Entry: req.Entry, Queued: queued,
		Input: req.Input, Plan: data, Created: e.options.Clock.Now(), Worker: e.options.Workers.Current(),
		Actor: req.Actor.OrNone(),
	})
	run.Delivery = store.NewDelivery(run.ID, req.Deliver)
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
		if e.stopping.Load() {
			return
		}
		e.failedLater(runID, "a held ticket answer could not be given to its run", e.answering().Redeliver(runID))
	})
}

// failureFlow is a failure that came from no step's result, such as asking for an agent's output. It carries the same
// mark as failureOf: the mark only ranks endings inside a group, so a run's own cancel stays a failed run.
func failureFlow(err error) flow {
	failed := flow{kind: flowFail, message: err.Error(), cutOff: errors.Is(err, context.Canceled)}
	switch {
	case errors.Is(err, wire.ErrUnreachable):
		failed.code = codeWorker
	case !failed.cutOff:
		failed.code = codeOutputFailed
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

// acting is a run as a control moves it under its lock, and as branchrun and waitdue reach it.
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

func (a acting) Top() *plan.Plan                             { return a.r.top }
func (a acting) Result(path string) (store.StepResult, bool) { return a.r.result(path) }
func (a acting) Drop(ctx context.Context)                    { a.r.contexts.Drop(ctx, a.r.held()) }
func (a acting) Failed() error                               { return a.r.failed() }
func (a acting) Lock() func()                                { return a.r.e.runs.Lock(a.r.run.ID) }
func (a acting) Next()                                       { a.r.continueNext() }

func (a acting) Thawed(thawed control.Thawed) {
	a.r.mu.Lock()
	for _, res := range thawed.Steps {
		a.r.saved[res.Path] = res
	}
	a.r.mu.Unlock()
}

// checkCompiled is checkAgainst with each schema compiled once and kept, for an agent's input and output.
func (e *Engine) checkCompiled(rawSchema json.RawMessage, value any) error {
	return e.schemas.Check(rawSchema, value)
}
