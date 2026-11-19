package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/loop"
	"github.com/baori-ai/baori/runtime/internal/engine/runlock"
	"github.com/baori-ai/baori/runtime/internal/engine/slice"
	"github.com/baori-ai/baori/runtime/internal/engine/slowtool"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/checkpoints"
	"github.com/baori-ai/baori/runtime/internal/tickets"
)

// scaleCommandName is guard scale, the one-server half of baori test --scale (section 7, B17).
const scaleCommandName = "scale"

// The words of a scale check's status.
const (
	scalePass    = "pass"
	scaleFail    = "fail"
	scaleSkipped = "skipped"
)

// scaleTimeLimit is how long acceptance 4 may take on one server under test-fast (NFR-4).
const scaleTimeLimit = 300 * time.Second

// scaleCheck is one acceptance test of section 11.4 as the scale mode found it.
type scaleCheck struct {
	Acceptance string `json:"acceptance"`
	Status     string `json:"status"`
	Reason     string `json:"reason"`
}

// scaleReport is what guard scale prints for one agent: each acceptance test it can run on one server, and warnings.
type scaleReport struct {
	Agent    string       `json:"agent"`
	Checks   []scaleCheck `json:"checks"`
	Warnings []string     `json:"warnings"`
}

// scaleInput is a project's scale/<agent>.json: the run input, and the answer each slow step's ticket is given.
type scaleInput struct {
	Input   any            `json:"input"`
	Tickets map[string]any `json:"tickets"`
}

// scaleLife is one run of the agent: its final record, the output of each of its loops, and every event it wrote.
type scaleLife struct {
	run     store.Run
	loops   map[string]string
	events  []store.Event
	answers []ticketAnswer
	took    time.Duration
	// killed says the guard was killed mid-batch: a loop had kept a checkpoint with items still to go.
	killed bool
	// sentBefore is how many outside actions the run had sent when the guard was killed.
	sentBefore int
}

// ticketAnswer is one early answer the scale mode gave a slow step's ticket, and whether the engine applied it.
type ticketAnswer struct {
	path    string
	applied bool
}

// runScale is guard scale: it runs one agent on its fakes in order, shuffled in lanes, and killed mid-batch at its
// first checkpoint with items still to go, and prints the report as JSON. A failed check is in the report, not an
// error.
func runScale(ctx context.Context, args []string, out io.Writer, logger *slog.Logger) error {
	options, err := parseCommand(scaleCommandName, args)
	if err != nil {
		return err
	}
	p, err := scalePlan(options.plans, options.agent)
	if err != nil {
		return err
	}
	in, err := readScaleInput(options.scaleInput)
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
func (r scaler) report(ctx context.Context) scaleReport {
	report := scaleReport{Agent: r.plan.Agent, Warnings: []string{}}
	loops := scaleLoopsOf(r.plan.Steps, "")
	if len(loops) == 0 {
		report.Checks = skippedAll("the agent has no each or reduce loop")
		return report
	}
	ordered, err := r.once(ctx, slice.LanesInOrder, storeMemory)
	var shuffled, restarted scaleLife
	if err == nil {
		shuffled, err = r.once(ctx, slice.LanesShuffled, storeMemory)
	}
	if err == nil {
		restarted, err = r.killedMidBatch(ctx)
	}
	if err != nil {
		report.Checks = []scaleCheck{{Acceptance: "4", Status: scaleFail, Reason: err.Error()}}
		return report
	}
	report.Checks = judge(loops, ordered, shuffled, restarted)
	report.Warnings = append(outsideReads(r.plan.Steps, loops), nearCeiling(ordered, shuffled, restarted)...)
	return report
}

// scaleLoop is a loop step of the plan, at its path, whether it is a reduce, and the step itself.
type scaleLoop struct {
	path   string
	reduce bool
	step   *plan.Step
}

// scaleLoopsOf finds the loops of steps that run once per run: inside a loop, paths are per item, so they are not read.
func scaleLoopsOf(steps []plan.Step, parent string) []scaleLoop {
	var found []scaleLoop
	for i := range steps {
		s := &steps[i]
		path := plan.Join(parent, s.ID)
		switch s.Kind {
		case plan.KindEach, plan.KindReduce:
			found = append(found, scaleLoop{path: path, reduce: s.Kind == plan.KindReduce, step: s})
		default:
			found = append(found, scaleLoopsOf(s.Steps, path)...)
		}
	}
	return found
}

func skippedAll(reason string) []scaleCheck {
	checks := []scaleCheck{}
	for _, n := range []string{"4", "5", "6", "7", "8", "16", "20"} {
		checks = append(checks, scaleCheck{Acceptance: n, Status: scaleSkipped, Reason: reason})
	}
	return checks
}

// once runs the agent to its end with the lanes given, under test-fast, on a fresh store.
func (r scaler) once(ctx context.Context, lanes, storeFile string) (scaleLife, error) {
	s := r.serving(lanes, storeFile, nil)
	early := &earlyAnswers{tickets: r.in.Tickets}
	s.minted = early.mint
	opened, e, err := r.started(ctx, &s)
	if err != nil {
		return scaleLife{}, err
	}
	defer func() { _ = opened.Close() }()
	defer e.Close()
	early.answer = e.AnswerTicket
	began := time.Now()
	runID, err := e.Start(engine.StartRequest{Plan: r.plan, Input: r.in.Input})
	if err != nil {
		return scaleLife{}, fmt.Errorf("starting %s: %w", r.plan.Agent, err)
	}
	e.Wait()
	early.wait()
	e.Wait()
	life, err := lifeOf(opened, runID, r.plan)
	life.took, life.answers = time.Since(began), early.given()
	return life, err
}

// killedMidBatch runs the agent shuffled on an embedded store and kills the guard as a process that dies mid-batch:
// right after a loop kept its first checkpoint with items still to go, holding the loop there. It then starts the
// guard again on the same store, its clock past the dead process's lease. A run that ends before any loop keeps such
// a checkpoint is never killed, and its life says so.
func (r scaler) killedMidBatch(ctx context.Context) (scaleLife, error) {
	file := filepath.Join(r.work, "scale.db")
	hold := &midLoopHold{reached: make(chan struct{}), release: make(chan struct{})}
	s := r.serving(slice.LanesShuffled, file, nil)
	s.checkpointed = hold.wrap
	opened, e, err := r.started(ctx, &s)
	if err != nil {
		return scaleLife{}, err
	}
	runID, err := e.Start(engine.StartRequest{Plan: r.plan, Input: r.in.Input})
	if err != nil {
		_ = opened.Close()
		e.Close()
		return scaleLife{}, fmt.Errorf("starting %s: %w", r.plan.Agent, err)
	}
	killed := hold.wait(ctx, opened, runID)
	sent := sentActions(opened, runID)
	_ = opened.Close()
	close(hold.release)
	e.Close()
	again := r.serving(slice.LanesShuffled, file, later{by: 2 * runlock.Term})
	reopened, e2, err := r.started(ctx, &again)
	if err != nil {
		return scaleLife{}, fmt.Errorf("restarting the guard: %w", err)
	}
	defer func() { _ = reopened.Close() }()
	defer e2.Close()
	e2.Wait()
	life, err := lifeOf(reopened, runID, r.plan)
	life.killed, life.sentBefore = killed, sent
	return life, err
}

// serving is the guard of one scale run: the project's flags, the lanes, the store and the clock given.
func (r scaler) serving(lanes, storeFile string, clock scheduler.Clock) serving {
	s := r.base
	s.options.lanes, s.options.store = lanes, storeFile
	if storeFile != storeMemory {
		s.options.runFolders = filepath.Join(r.work, "runs")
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
func lifeOf(s store.Store, runID string, p *plan.Plan) (scaleLife, error) {
	run, _, err := s.LoadRun(runID)
	if err != nil {
		return scaleLife{}, fmt.Errorf("reading run %s: %w", runID, err)
	}
	life := scaleLife{run: run, loops: map[string]string{}}
	for _, l := range scaleLoopsOf(p.Steps, "") {
		step, _ := s.Step(runID, l.path)
		data, _ := json.Marshal(step.Output)
		life.loops[l.path] = string(data)
	}
	life.events, _ = s.Events(runID, 0)
	return life, nil
}

// judge reads the three runs as acceptance tests 4, 5, 6, 7, 8, 16 and 20.
func judge(loops []scaleLoop, ordered, shuffled, restarted scaleLife) []scaleCheck {
	differ := differing(loops, ordered, shuffled)
	repeated := repeatedActions(restarted.events)
	lost := lostAnswers(ordered, shuffled)
	return []scaleCheck{
		lanesCheck(differ, ordered, shuffled),
		reduceCheck(loops, differ),
		actionsCheck(repeated, restarted),
		restartCheck(loops, ordered, restarted),
		{Acceptance: "8", Status: scaleSkipped, Reason: "INDEX.md against the run database is proved by " +
			"test/run-folder-acceptance.test.ts; the scale mode does not read run folders"},
		hiddenCheck(differ, repeated, lost, ordered),
		{Acceptance: "20", Status: scaleSkipped, Reason: "a knowledge sync is not an agent's loop; acceptance 20 " +
			"is test/sync-run-acceptance.test.ts"},
	}
}

func lanesCheck(differ []string, ordered, shuffled scaleLife) scaleCheck {
	switch {
	case ordered.run.Status != store.RunCompleted:
		return scaleCheck{Acceptance: "4", Status: scaleFail, Reason: "the run in order ended " + ordered.run.Status}
	case len(differ) > 0:
		return failedIf("4", differ, "", "hidden dependency between the items of loop ")
	case shuffled.took > scaleTimeLimit:
		return scaleCheck{Acceptance: "4", Status: scaleFail, Reason: fmt.Sprintf(
			"lanes took %s, more than %s", shuffled.took.Round(time.Second), scaleTimeLimit)}
	}
	return scaleCheck{Acceptance: "4", Status: scalePass, Reason: fmt.Sprintf(
		"lanes shuffled match the in-order result in %s", shuffled.took.Round(time.Millisecond))}
}

func reduceCheck(loops []scaleLoop, differ []string) scaleCheck {
	for _, l := range loops {
		if l.reduce {
			return failedIf("5", only(differ, l.path), "a reduce ran one item at a time and gave the in-order "+
				"result", "a reduce gave another result in lanes: ")
		}
	}
	return scaleCheck{Acceptance: "5", Status: scaleSkipped, Reason: "the agent has no reduce loop"}
}

// notKilled is why acceptance 6 and 7 are skipped when the run ended before the guard could be killed mid-batch.
func notKilled() string {
	return fmt.Sprintf("the run ended before any loop kept a checkpoint with items still to go, so the guard "+
		"was never killed mid-batch; a loop checkpoints every %d items or %s under test-fast, so give it more items",
		loop.BatchCap, testFastEvery())
}

func testFastEvery() time.Duration {
	fast, _ := slice.ProfileNamed(slice.ProfileTestFast)
	return fast.CheckpointEvery
}

// actionsCheck is acceptance 6: after a kill mid-batch that came after an outside action was sent, no action is sent
// twice. Without such a kill nothing was tested, so it is skipped saying why.
func actionsCheck(repeated []string, restarted scaleLife) scaleCheck {
	switch {
	case !restarted.killed:
		return scaleCheck{Acceptance: "6", Status: scaleSkipped, Reason: notKilled()}
	case restarted.sentBefore == 0:
		return scaleCheck{Acceptance: "6", Status: scaleSkipped, Reason: "the run had sent no outside action " +
			"when the guard was killed mid-batch, so none could be sent twice"}
	}
	return failedIf("6", repeated, fmt.Sprintf("killed mid-batch after %d outside actions, the run sent none twice",
		restarted.sentBefore), "repeated action after the forced restart at ")
}

func restartCheck(loops []scaleLoop, ordered, restarted scaleLife) scaleCheck {
	if !restarted.killed {
		return scaleCheck{Acceptance: "7", Status: scaleSkipped, Reason: notKilled()}
	}
	if restarted.run.Status != store.RunCompleted {
		return scaleCheck{Acceptance: "7", Status: scaleFail, Reason: "after the forced restart the run ended " +
			restarted.run.Status}
	}
	return failedIf("7", differing(loops, ordered, restarted), "killed mid-batch, the run continued from its "+
		"last checkpoint to the in-order result", "after the forced restart a different result in loop ")
}

func hiddenCheck(differ, repeated, lost []string, ordered scaleLife) scaleCheck {
	var found []string
	for _, path := range differ {
		found = append(found, "hidden dependency in loop "+path)
	}
	for _, path := range repeated {
		found = append(found, "repeated action at "+path)
	}
	for _, path := range lost {
		found = append(found, "lost early ticket answer at "+path)
	}
	if len(found) > 0 {
		return scaleCheck{Acceptance: "16", Status: scaleFail, Reason: joined(found)}
	}
	reason := "no hidden dependency and no repeated action"
	if len(ordered.answers) > 0 {
		reason += "; every ticket answer given early and twice was applied once"
	}
	return scaleCheck{Acceptance: "16", Status: scalePass, Reason: reason}
}

func failedIf(n string, found []string, passed, failure string) scaleCheck {
	if len(found) == 0 {
		return scaleCheck{Acceptance: n, Status: scalePass, Reason: passed}
	}
	return scaleCheck{Acceptance: n, Status: scaleFail, Reason: failure + joined(found)}
}

func joined(found []string) string {
	out := ""
	for i, f := range found {
		if i > 0 {
			out += ", "
		}
		out += f
	}
	return out
}

func only(found []string, path string) []string {
	for _, f := range found {
		if f == path {
			return []string{f}
		}
	}
	return nil
}

// differing names the loops whose outputs differ between two runs.
func differing(loops []scaleLoop, a, b scaleLife) []string {
	var found []string
	for _, l := range loops {
		if a.loops[l.path] != b.loops[l.path] {
			found = append(found, l.path)
		}
	}
	return found
}

// repeatedActions names each step that sent an outside action under more than one operation: one action sent
// twice, which a provider takes as two. A retry under the same operation is the same action.
func repeatedActions(stream []store.Event) []string {
	operations := map[string]map[string]bool{}
	for _, event := range stream {
		if event.Name != events.NameWriteSent {
			continue
		}
		path := stepPathOf(event.Value["step"])
		operation := fmt.Sprint(event.Value["operationId"])
		if operations[path] == nil {
			operations[path] = map[string]bool{}
		}
		operations[path][operation] = true
	}
	var found []string
	for path, sent := range operations {
		if len(sent) > 1 {
			found = append(found, path)
		}
	}
	sort.Strings(found)
	return found
}

func stepPathOf(value any) string {
	var ref events.StepRef
	data, _ := json.Marshal(value)
	_ = json.Unmarshal(data, &ref)
	return ref.Path
}

// lostAnswers names each slow step whose early answer was lost: the run still waits on it, or no answer was kept.
func lostAnswers(lives ...scaleLife) []string {
	var found []string
	for _, life := range lives {
		applied := map[string]int{}
		for _, a := range life.answers {
			if a.applied {
				applied[a.path]++
			} else if _, seen := applied[a.path]; !seen {
				applied[a.path] = 0
			}
		}
		for path, n := range applied {
			if n != 1 || life.run.Status == store.RunWaiting {
				found = append(found, path)
			}
		}
	}
	sort.Strings(found)
	return found
}

// outsideReads is the warning of each loop whose items do not come from a connector read tool: a list made by a code
// step, given in the run input or held anywhere else in the context is read outside the connectors, so the guard
// cannot slice its reading. It never fails the scale test.
func outsideReads(steps []plan.Step, loops []scaleLoop) []string {
	warnings := []string{}
	for _, l := range loops {
		if l.step == nil || l.step.Tool != "" {
			continue
		}
		if from, ok := listSource(steps, l.step.Reads); ok {
			warnings = append(warnings, "loop "+l.path+" takes its items from "+from+
				", not from a connector read tool, which cannot be sliced")
		}
	}
	return warnings
}

// listSource says where a loop's list comes from, and false when it is the output of a connector read tool.
func listSource(steps []plan.Step, reads []string) (string, bool) {
	if len(reads) == 0 {
		return "no list it names", true
	}
	read := reads[0]
	first, _, _ := strings.Cut(read, ".")
	if first == "input" {
		return "the run input " + read, true
	}
	from := stepNamed(steps, first)
	switch {
	case from == nil:
		return "the context value " + read, true
	case from.Kind == plan.KindTool && from.Access != plan.AccessWrite:
		return "", false
	default:
		return from.Kind + " step " + first + " (" + read + ")", true
	}
}

// stepNamed finds the step of an id anywhere in the steps, or nil.
func stepNamed(steps []plan.Step, id string) *plan.Step {
	for i := range steps {
		if steps[i].ID == id {
			return &steps[i]
		}
		if found := stepNamed(steps[i].Steps, id); found != nil {
			return found
		}
	}
	return nil
}

// nearCeiling is the warning of each step that ran near its ceiling, as work that cannot be sliced does. It never
// fails the scale test.
func nearCeiling(lives ...scaleLife) []string {
	seen := map[string]bool{}
	warnings := []string{}
	for _, life := range lives {
		for _, event := range life.events {
			if event.Name != events.NameWorkNearCeiling {
				continue
			}
			path := stepPathOf(event.Value["step"])
			if !seen[path] {
				seen[path] = true
				warnings = append(warnings, "step "+path+" ran near its ceiling, which cannot be sliced")
			}
		}
	}
	return warnings
}

// earlyAnswers gives each slow step's ticket its answer as soon as the ticket is made, before the step has parked,
// and then once more.
type earlyAnswers struct {
	tickets  map[string]any
	answer   func(tickets.Ref, any) (bool, error)
	mu       sync.Mutex
	pending  sync.WaitGroup
	answered []ticketAnswer
}

func (a *earlyAnswers) mint(ref tickets.Ref) {
	payload, ok := a.tickets[ref.Path]
	if !ok {
		payload, ok = a.tickets[lastSegment(ref.Path)]
	}
	if !ok {
		return
	}
	a.pending.Go(func() {
		for range 2 {
			applied, _ := a.answer(ref, payload)
			a.mu.Lock()
			a.answered = append(a.answered, ticketAnswer{path: ref.Path, applied: applied})
			a.mu.Unlock()
		}
	})
}

func (a *earlyAnswers) wait() { a.pending.Wait() }

func (a *earlyAnswers) given() []ticketAnswer {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.answered
}

// mintTold tells the scale mode each ticket made, after the guard's minter made it.
type mintTold struct {
	slowtool.Minter
	told func(tickets.Ref)
}

func (m mintTold) Mint(ref tickets.Ref) string {
	address := m.Minter.Mint(ref)
	m.told(ref)
	return address
}

// lastSegment is a step path's own id: the last part after the loop and item parts.
func lastSegment(path string) string {
	return path[strings.LastIndex(path, "/")+1:]
}
