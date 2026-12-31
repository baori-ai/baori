package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/guard/scale"
	"github.com/baori-ai/baori/runtime/cmd/guard/serveflags"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/runlock"
	"github.com/baori-ai/baori/runtime/internal/engine/slice"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/checkpoints"
)

// scaleCommandName is guard scale, the one-server half of baori test --scale (section 7, B17).
const scaleCommandName = serveflags.Scale

// scaleInput is a project's scale/<agent>.json: the run input, and the answer each slow step's ticket is given.
type scaleInput struct {
	Input   any            `json:"input"`
	Tickets map[string]any `json:"tickets"`
}

// runScale is guard scale: it runs one agent on its fakes in order, shuffled in lanes, and killed mid-batch at its
// first checkpoint with items still to go, and prints the report as JSON. A failed check is in the report, not an
// error.
func runScale(ctx context.Context, args []string, out io.Writer, logger *slog.Logger) error {
	options, err := parseCommand(scaleCommandName, args)
	if err != nil {
		return err
	}
	p, err := scalePlan(options.Plans, options.Agent)
	if err != nil {
		return err
	}
	in, err := readScaleInput(options.ScaleInput)
	if err != nil {
		return err
	}
	work, err := os.MkdirTemp("", "baori-scale-")
	if err != nil {
		return fmt.Errorf("guard scale: a working folder: %w", err)
	}
	defer func() { _ = os.RemoveAll(work) }()
	r := scaler{
		base: serving{options: options, logger: logger, clock: scheduler.SystemClock{}}, plan: p, in: in,
		work: work,
	}
	report := r.report(ctx)
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")
	return encoder.Encode(report)
}

// scalePlan finds the compiled plan of the agent among the plans.
func scalePlan(dir, agent string) (*plan.Plan, error) {
	if agent == "" {
		return nil, fmt.Errorf("guard scale needs --agent")
	}
	names, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil || len(names) == 0 {
		return nil, fmt.Errorf("guard scale: no compiled plan in %s, run baori build first", dir)
	}
	for _, name := range names {
		file, err := os.Open(name) //nolint:gosec // a plan the build wrote
		if err != nil {
			return nil, fmt.Errorf("guard scale: reading %s: %w", name, err)
		}
		p, err := plan.Decode(file)
		_ = file.Close()
		if err == nil && p.Agent == agent {
			return p, nil
		}
	}
	return nil, fmt.Errorf("guard scale: no plan of agent %s in %s", agent, dir)
}

func readScaleInput(path string) (scaleInput, error) {
	var in scaleInput
	if path == "" {
		return in, nil
	}
	data, err := os.ReadFile(path) //nolint:gosec // the project's own scale file
	if err != nil {
		return in, fmt.Errorf("guard scale: reading %s: %w", path, err)
	}
	if err := json.Unmarshal(data, &in); err != nil {
		return in, fmt.Errorf("guard scale: %s is not a scale file: %w", path, err)
	}
	return in, nil
}

// scaler runs the scale checks of one agent.
type scaler struct {
	base serving
	plan *plan.Plan
	in   scaleInput
	work string
}

// report runs the agent three times and judges acceptance tests 4, 5, 6, 7, 8, 16 and 20 on one server.
func (r scaler) report(ctx context.Context) scale.Report {
	report := scale.Report{Agent: r.plan.Agent, Warnings: []string{}}
	loops := scale.LoopsOf(r.plan.Steps, "")
	if len(loops) == 0 {
		report.Checks = scale.SkippedAll("the agent has no each or reduce loop")
		return report
	}
	ordered, err := r.once(ctx, slice.LanesInOrder, storeMemory)
	var shuffled, restarted scale.Life
	if err == nil {
		shuffled, err = r.once(ctx, slice.LanesShuffled, storeMemory)
	}
	if err == nil {
		restarted, err = r.killedMidBatch(ctx)
	}
	if err != nil {
		report.Checks = []scale.Check{{Acceptance: "4", Status: scale.Fail, Reason: err.Error()}}
		return report
	}
	report.Checks = scale.Judge(loops, ordered, shuffled, restarted)
	warnings := scale.NearCeiling(ordered, shuffled, restarted)
	report.Warnings = append(scale.OutsideReads(r.plan.Steps, loops), warnings...)
	return report
}

// once runs the agent to its end with the lanes given, under test-fast, on a fresh store.
func (r scaler) once(ctx context.Context, lanes, storeFile string) (scale.Life, error) {
	s := r.serving(lanes, storeFile, nil)
	early := &scale.EarlyAnswers{Tickets: r.in.Tickets}
	s.minted = early.Mint
	opened, e, err := r.started(ctx, &s)
	if err != nil {
		return scale.Life{}, err
	}
	defer func() { _ = opened.Close() }()
	defer e.Close()
	early.Answer = e.AnswerTicket
	began := time.Now()
	runID, err := e.Start(engine.StartRequest{Plan: r.plan, Input: r.in.Input})
	if err != nil {
		return scale.Life{}, fmt.Errorf("starting %s: %w", r.plan.Agent, err)
	}
	e.Wait()
	early.Wait()
	e.Wait()
	life, err := lifeOf(opened, runID, r.plan)
	life.Took, life.Answers = time.Since(began), early.Given()
	return life, err
}

// killedMidBatch runs the agent shuffled on an embedded store and kills the guard as a process that dies mid-batch:
// right after a loop kept its first checkpoint with items still to go, holding the loop there. It then starts the
// guard again on the same store, its clock past the dead process's lease. A run that ends before any loop keeps such
// a checkpoint is never killed, and its life says so.
func (r scaler) killedMidBatch(ctx context.Context) (scale.Life, error) {
	file := filepath.Join(r.work, "scale.db")
	hold := &midLoopHold{reached: make(chan struct{}), release: make(chan struct{})}
	s := r.serving(slice.LanesShuffled, file, nil)
	s.checkpointed = hold.wrap
	opened, e, err := r.started(ctx, &s)
	if err != nil {
		return scale.Life{}, err
	}
	runID, err := e.Start(engine.StartRequest{Plan: r.plan, Input: r.in.Input})
	if err != nil {
		_ = opened.Close()
		e.Close()
		return scale.Life{}, fmt.Errorf("starting %s: %w", r.plan.Agent, err)
	}
	killed := hold.wait(ctx, opened, runID)
	sent := sentActions(opened, runID)
	_ = opened.Close()
	close(hold.release)
	e.Close()
	again := r.serving(slice.LanesShuffled, file, later{by: 2 * runlock.Term})
	reopened, e2, err := r.started(ctx, &again)
	if err != nil {
		return scale.Life{}, fmt.Errorf("restarting the guard: %w", err)
	}
	defer func() { _ = reopened.Close() }()
	defer e2.Close()
	e2.Wait()
	life, err := lifeOf(reopened, runID, r.plan)
	life.Killed, life.SentBefore = killed, sent
	return life, err
}

// serving is the guard of one scale run: the project's flags, the lanes, the store and the clock given.
func (r scaler) serving(lanes, storeFile string, clock scheduler.Clock) serving {
	s := r.base
	s.options.Lanes, s.options.Store = lanes, storeFile
	if storeFile != storeMemory {
		s.options.RunFolders = filepath.Join(r.work, "runs")
	}
	if clock != nil {
		s.clock = clock
	}
	fast, _ := slice.ProfileNamed(slice.ProfileTestFast)
	s.slices = fast.Policy()
	return s
}

func (r scaler) started(ctx context.Context, s *serving) (kept, *engine.Engine, error) {
	opened, e, api, err := start(ctx, s)
	if err != nil {
		return kept{}, nil, fmt.Errorf("starting the guard: %w", err)
	}
	if err := startSlowTools(*s, e, api); err != nil {
		_ = opened.Close()
		e.Close()
		return kept{}, nil, err
	}
	return opened, e, nil
}

// later is the system clock moved on, as the clock of a process started after the dead one's lease ran out.
type later struct{ by time.Duration }

func (l later) Now() time.Time { return time.Now().Add(l.by) }

func (later) Sleep(ctx context.Context, d time.Duration) error {
	return scheduler.SystemClock{}.Sleep(ctx, d)
}

// midLoopHold holds the first loop that keeps a checkpoint with items still to go, once the checkpoint is kept, until
// the scale mode has killed the guard, so the kill falls mid-batch and never after the loop ended.
type midLoopHold struct {
	checkpoints.Book
	once    sync.Once
	reached chan struct{}
	release chan struct{}
}

func (h *midLoopHold) wrap(book checkpoints.Book) checkpoints.Book {
	h.Book = book
	return h
}

// Save keeps the checkpoint, then holds the loop at the first one with items still to go until the guard is killed.
func (h *midLoopHold) Save(ctx context.Context, cp checkpoints.Checkpoint, items []checkpoints.Item) error {
	err := h.Book.Save(ctx, cp, items)
	if err != nil || cp.Status != checkpoints.Running {
		return err
	}
	first := false
	h.once.Do(func() {
		first = true
		close(h.reached)
	})
	if first {
		<-h.release
	}
	return nil
}

// wait waits until a loop is held mid-batch, and says so, or until the run stopped running without one.
func (h *midLoopHold) wait(ctx context.Context, s store.Store, runID string) bool {
	for ctx.Err() == nil {
		select {
		case <-h.reached:
			return true
		case <-time.After(5 * time.Millisecond):
		}
		if run, _, err := s.LoadRun(runID); err == nil && run.Status != store.RunRunning {
			break
		}
	}
	select {
	case <-h.reached:
		return true
	default:
		return false
	}
}

// sentActions counts the outside actions a run has sent so far.
func sentActions(s store.Store, runID string) int {
	stream, _ := s.Events(runID, 0)
	n := 0
	for _, event := range stream {
		if event.Name == events.NameWriteSent {
			n++
		}
	}
	return n
}

// lifeOf reads a run's end back: its record, each loop's output as JSON, and its events.
func lifeOf(s store.Store, runID string, p *plan.Plan) (scale.Life, error) {
	run, _, err := s.LoadRun(runID)
	if err != nil {
		return scale.Life{}, fmt.Errorf("reading run %s: %w", runID, err)
	}
	life := scale.Life{Run: run, Loops: map[string]string{}}
	for _, l := range scale.LoopsOf(p.Steps, "") {
		step, _ := s.Step(runID, l.Path)
		data, _ := json.Marshal(step.Output)
		life.Loops[l.Path] = string(data)
	}
	life.Events, _ = s.Events(runID, 0)
	return life, nil
}

// roomIn asks a store with a connection pool how much of it is free. The embedded file and the Data API have no pool
// to ask, so they give nil and a loop's lanes never move for them.
func roomIn(opened any) func() slice.Room {
	pool, ok := opened.(interface{ Room() (int, bool) })
	if !ok {
		return nil
	}
	return func() slice.Room {
		free, pooled := pool.Room()
		return slice.Room{Pooled: pooled, Free: free}
	}
}

// roomOf is the room of the store serve opened, or nil when none was.
func roomOf(s serving) func() slice.Room {
	if s.kept == nil {
		return nil
	}
	return s.kept.room
}
