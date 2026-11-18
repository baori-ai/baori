// Package engine is the pure interpreter of a plan. It never evaluates user code: mappings, conditions, outputs, tool
// and code bodies and AI fakes are asked of the worker, and everything a run needs to continue lives in the store.
package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/check"
	"github.com/baori-ai/baori/runtime/internal/engine/control"
	"github.com/baori-ai/baori/runtime/internal/engine/drivers"
	"github.com/baori-ai/baori/runtime/internal/engine/hidden"
	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/engine/runlock"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/engine/slowtool"
	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine/modelcall"
	"github.com/baori-ai/baori/runtime/internal/engine/workerset"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/store"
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
var ErrInput = errors.New("the input does not match the schema")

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
	options   Options
	spawn     func(func(context.Context))
	cancel    context.CancelFunc
	owner     *drivers.Set
	mu        sync.Mutex
	runs      *runlock.Set
	listeners map[*listener]struct{}
	kinds     map[string]kind
	schemas   sync.Map
	sweeps    slowtool.Sweeps
	control   control.Gate
}

// New returns an engine with the narrower default for every option left empty.
func New(options Options) *Engine {
	ctx, cancel := context.WithCancel(context.Background())
	e := &Engine{
		options: withDefaults(options), cancel: cancel, owner: drivers.New(),
		listeners: map[*listener]struct{}{}, kinds: withHandOver(kindTable()), control: control.New(options.Controls),
	}
	e.spawn = func(work func(context.Context)) {
		e.owner.Go(func() { work(ctx) })
	}
	e.runs = runlock.New(e.owner.Go).Within(ctx).Leased(options.Leases)
	e.options.Store = e.runs.Guard(e.options.Store)
	return e
}

func withDefaults(options Options) Options {
	filled := options
	if filled.Workers == nil {
		filled.Workers = NewWorkers("", filled.Worker)
	}
	if filled.Mode == "" {
		filled.Mode = ModeFakes
	}
	if filled.Clock == nil {
		filled.Clock = scheduler.SystemClock{}
	}
	if filled.IDs == nil {
		filled.IDs = stepplan.RandomIDs{}
	}
	if filled.Logger == nil {
		filled.Logger = slog.Default()
	}
	return filled
}

// Wait blocks until no run is being driven: each one has finished or is paused in the store.
func (e *Engine) Wait() {
	e.owner.Wait()
}

// Close cancels every run being driven and waits for them to stop.
func (e *Engine) Close() {
	e.cancel()
	e.owner.Wait()
	if e.options.Channels != nil {
		e.options.Channels.Close()
	}
}

func (e *Engine) lockRun(runID string) func() {
	return e.runs.Lock(runID)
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

// failedLater logs what work that ran after a drive could not do, as nobody waits for its answer.
func (e *Engine) failedLater(runID, what string, err error) {
	if err != nil {
		e.options.Logger.Error(what, slog.String("runId", runID), slog.Any("error", err))
	}
}

// Check refuses a plan this guard cannot run, before any step runs, with a sentence that names the step.
func (e *Engine) Check(p *plan.Plan) error {
	var found error
	plan.Walk(p, func(path string, s *plan.Step) {
		if found == nil {
			found = e.checkStep(path, s)
		}
	})
	if found != nil {
		return found
	}
	for _, sentence := range []string{plan.SiblingRead(p), check.FallbackOfBoundWrite(p)} {
		if sentence != "" {
			return fmt.Errorf("%w: %s", ErrRefused, sentence)
		}
	}
	return conditionalGroupBinding(p)
}

func (e *Engine) checkStep(path string, s *plan.Step) error {
	if _, known := e.kinds[s.Kind]; !known {
		return fmt.Errorf("%w: step %s is a %s step, which is not supported by this guard yet", ErrRefused, path, s.Kind)
	}
	if e.options.Mode == ModeLive {
		live := check.Live{Models: e.options.Models != nil, Memory: e.options.Memory, Tools: e.options.Tools}
		if err := check.LiveStep(path, s, live); err != nil {
			return fmt.Errorf("%w: %w", ErrRefused, err)
		}
	}
	if s.Kind == plan.KindApproval && s.Count > len(s.Approvers) {
		return fmt.Errorf("%w: step %s asks for %d approvals from %d approvers, list as many approvers as it needs",
			ErrRefused, path, s.Count, len(s.Approvers))
	}
	return nil
}

// StartRequest says what to run.
type StartRequest struct {
	Plan     *plan.Plan
	Input    any
	ThreadID string
	Entry    string
	Actor    events.Actor
}

// Start checks the plan and the input, records the run and starts driving it. It returns the run id at once.
func (e *Engine) Start(req StartRequest) (string, error) {
	if err := e.control.AtOnce(); err != nil {
		return "", err
	}
	if err := e.Check(req.Plan); err != nil {
		return "", err
	}
	if err := e.checkCompiled(req.Plan.Input, req.Input); err != nil {
		return "", err
	}
	queued, err := e.control.Start()
	if err != nil {
		return "", err
	}
	data, err := json.Marshal(req.Plan)
	if err != nil {
		return "", fmt.Errorf("encoding the plan of %s: %w", req.Plan.Agent, err)
	}
	run := e.newRun(req, data, queued)
	if err := e.options.Store.CreateRun(run); err != nil {
		return "", fmt.Errorf("recording the run: %w", err)
	}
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

func (e *Engine) newRun(req StartRequest, data []byte, queued bool) store.Run {
	thread := req.ThreadID
	if thread == "" {
		thread = "thread_" + e.options.IDs.Hex(idSize)
	}
	return store.Run{
		ID: "run_" + e.options.IDs.Hex(idSize), Agent: req.Plan.Agent, ThreadID: thread, Mode: e.options.Mode,
		Status: map[bool]string{false: store.RunRunning, true: store.RunQueued}[queued], Input: req.Input, Plan: data,
		TraceID: e.options.IDs.Hex(traceSize), RootSpan: e.options.IDs.Hex(spanSize),
		Created: e.options.Clock.Now(), Worker: e.options.Workers.Current(),
		Actor: req.Actor.OrNone(), Entry: req.Entry,
	}
}

func (e *Engine) resume(runID string) {
	e.spawn(func(ctx context.Context) {
		e.drive(ctx, runID)
		e.failedLater(runID, "a held ticket answer could not be given to its run", e.answering().Redeliver(runID))
	})
}

const (
	idSize    = 13
	traceSize = 16
	spanSize  = 8
)

// failureFlow is a failure that came from no step's result, such as asking for an agent's output. It carries the same
// mark as failureOf: the mark only ranks endings inside a group, so a run's own cancel stays a failed run.
func failureFlow(err error) flow {
	cutOff := errors.Is(err, context.Canceled)
	if errors.Is(err, wire.ErrUnreachable) {
		return flow{kind: flowFail, code: codeWorker, message: err.Error(), cutOff: cutOff}
	}
	return flow{kind: flowFail, message: err.Error(), cutOff: cutOff}
}

// keyEvent names the event a wait ended on.
const keyEvent = "event"

// expireTickets is the sweep's turn at a waiting run whose ticket deadline passed, or whose deadline is not known yet
// as it parked before runs kept one. Under the run's lock it reloads the run and fails each step whose deadline passed
// with no answer kept for its attempt, then resumes the run so its failure handling decides; a run with none due only
// has its deadline written. A run this process is busy with is left to a later sweep, which then takes the runs with
// no deadline written again.
func (e *Engine) expireTickets(runID string, now time.Time) error {
	if busy := e.runs.Of(runID); busy.TryLock() {
		busy.Unlock()
	} else {
		e.sweeps.Again()
		return nil
	}
	defer e.lockRun(runID)()
	r, err := e.load(runID)
	if err != nil || r.run.Status != store.RunWaiting {
		return err
	}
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
	if err := r.failed(); err != nil {
		return err
	}
	e.resume(runID)
	return nil
}

// controlled stops or holds a run at its checkpoint, between steps, as the control in force rules.
func (r *runner) controlled(verdict seams.Verdict) flow {
	r.append(events.Custom(events.NameControlApplied, control.Event(verdict, r.e.options.Clock.Now())), r.rootTrace())
	if verdict.Outcome == seams.OutcomeHold {
		r.run.HeldFrom, r.run.HeldAt = store.RunRunning, r.e.options.Clock.Now()
		return flow{kind: flowPause, status: store.RunHeld}
	}
	r.run.Reason = control.Reason(verdict)
	return flow{kind: flowStop, message: r.run.Reason}
}

// Act brings one waiting, parked, queued or held run in line with a control, under the run's lock.
func (e *Engine) Act(runID string, verdict seams.Verdict) error {
	unlock := e.lockRun(runID)
	r, err := e.load(runID)
	if err != nil {
		unlock()
		return err
	}
	step := control.Step(r.run.Status, verdict)
	if step == control.StepEnd || step == control.StepHold {
		r.append(events.Custom(events.NameControlApplied, control.Event(verdict, e.options.Clock.Now())), r.rootTrace())
	}
	switch step {
	case control.StepEnd:
		r.run.Reason = control.Reason(verdict)
		r.endWithOutcome(flow{kind: flowStop, message: r.run.Reason}, nil)
		err = control.Close(e.options.Store, runID, e.options.Clock.Now())
	case control.StepHold:
		r.run.HeldFrom, r.run.HeldAt = r.run.Status, e.options.Clock.Now()
		r.setStatus(store.RunHeld)
	case control.StepRelease, control.StepStart:
		err = r.thaw()
		back := control.Back(r.run.HeldFrom)
		r.run.HeldFrom, r.run.HeldAt = "", time.Time{}
		r.setStatus(back)
	}
	answered := control.Answered(r.savedSteps())
	unlock()
	return errors.Join(err, r.failed(), e.goOn(runID, step, r.run.Status, answered))
}

// thaw moves a released run's deadlines on by how long it was held, and arms their wakes again.
func (r *runner) thaw() error {
	thawed, err := control.Thaw(r.e.options.Store, r.run, r.savedSteps(), control.HeldFor(r.run, r.e.options.Clock.Now()))
	r.mu.Lock()
	for _, res := range thawed.Steps {
		r.saved[res.Path] = res
	}
	r.mu.Unlock()
	r.run.Deadline = thawed.Deadline
	for _, approval := range thawed.Approvals {
		r.e.armApproval(approval)
	}
	r.e.arm(slog.String("runId", r.run.ID), slowtool.TicketWakes(r.run.ID, thawed.Steps)...)
	return err
}

// goOn drives a run a control started or released, or gives a waiting one its kept answers.
func (e *Engine) goOn(runID, step, status string, answered bool) error {
	woken := step == control.StepRelease || step == control.StepStart
	if woken && status == store.RunRunning || answered && (step == control.StepRelease || step == control.StepGive) {
		e.resume(runID)
		return nil
	}
	if step == control.StepRelease || step == control.StepGive {
		return e.answering().Redeliver(runID)
	}
	return nil
}

// Enforce brings every waiting, parked, queued and held run in line with the control in force.
func (e *Engine) Enforce() error {
	return e.parked().Settle()
}

// Release resumes held runs with their held answers.
func (e *Engine) Release(ids []string, who string) (int, error) {
	return e.parked().Release(ids, who)
}

// Cancel ends held runs as Stop does.
func (e *Engine) Cancel(ids []string, who string) (int, error) {
	return e.parked().Cancel(ids, who)
}

func (e *Engine) parked() control.Parked {
	return control.Parked{Gate: e.control, Store: e.options.Store, Runs: e, Now: e.options.Clock.Now}
}
