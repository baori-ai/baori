package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/builtin"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine/finishing"
	"github.com/baori-ai/baori/runtime/internal/engine/grant"
	"github.com/baori-ai/baori/runtime/internal/engine/groupsplit"
	"github.com/baori-ai/baori/runtime/internal/engine/ledger"
	"github.com/baori-ai/baori/runtime/internal/engine/loop"
	"github.com/baori-ai/baori/runtime/internal/engine/loop/paged"
	"github.com/baori-ai/baori/runtime/internal/engine/planpath"
	"github.com/baori-ai/baori/runtime/internal/engine/research"
	"github.com/baori-ai/baori/runtime/internal/engine/scope"
	"github.com/baori-ai/baori/runtime/internal/engine/slice"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/ratelimit"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/checkpoints"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// heldStep is an inner step result of a loop held for the loop's next checkpoint.
type heldStep struct {
	path string
	res  store.StepResult
}

// checkpointed wires a loop to the checkpoint book: it reads where a checkpoint left the loop, holds the done results
// of the loop's inner steps, and writes them with the bookmark in batches. With no book the loop runs as before, every
// inner result saved as it comes. The returned release writes whatever is still held once the loop has ended, and
// says whether the loop handed its run over to the next invocation at a checkpoint. A checkpoint that cannot be read
// is an error, so the loop drives no item it may already have done.
func (r *runner) checkpointed(
	ctx context.Context, a at, host *loop.Host,
) (release func() (handedOver bool), err error) {
	book := r.e.options.Checkpoints
	if book == nil {
		return func() bool { return false }, nil
	}
	resume, count, err := r.resumeLoop(ctx, book, a.path)
	if err != nil {
		return nil, fmt.Errorf("reading the checkpoint of loop %s: %w", a.path, err)
	}
	if r.finishesIn(a.path) {
		host.Resume = resume
		return func() bool { return false }, nil
	}
	r.mu.Lock()
	if r.holds == nil {
		r.holds = map[string][]heldStep{}
	}
	r.holds[a.path] = []heldStep{}
	r.mu.Unlock()
	batches := (&loop.Batches{
		Every: r.slices().CheckpointEvery(), Cap: loop.BatchCap, Now: r.e.options.Clock.Now, Count: count,
		Write:    func(saved loop.Saved) error { return r.writeCheckpoint(ctx, a, book, saved) },
		HandOver: r.handsOverSince,
	}).Begin()
	handedOver := false
	host.Resume, host.Page = resume, batches.Page
	host.Ended = func(out loop.Outcome) {
		handedOver = out.HandedOver
		if err := batches.End(out); err != nil {
			r.fail(err)
		}
	}
	return func() bool {
		for _, held := range r.takeHeld(a.path, true) {
			r.saveNow(held.path, held.res)
		}
		return handedOver
	}, nil
}

// slices is the run's slice policy, clamped so an in-order loop gets one lane: the policy the guard was
// given, else the plan's profile on the host's dials.
func (r *runner) slices() slice.Policy {
	if r.e.options.Slices != nil {
		return slice.Clamp(r.e.options.Slices)
	}
	return slice.Clamp(r.e.options.Dials.ForPlan(r.top.Profile))
}

// lanesFor asks the slice policy before every page of a loop how many lanes it runs in, given the items left, whether
// the loop's own calls met a rate limit since the last page, and the connections the store has free.
func (r *runner) lanesFor(a at, limited *ratelimit.Seen) func(left int) int {
	watch := slice.LaneWatch{
		Policy: r.slices(), Loop: slice.LoopRef{Path: a.path, InOrder: a.step.Kind != plan.KindEach},
	}
	return func(left int) int {
		r.itemsLeft(a.path, left)
		signals := slice.LaneSignals{ItemsLeft: left, RateLimited: limited.Take()}
		if r.e.options.StoreRoom != nil {
			signals.Store = r.e.options.StoreRoom()
		}
		return r.e.options.Lanes.Cap(watch.Next(signals))
	}
}

// handsOver asks the slice policy, between two steps, whether this invocation hands the run over to the next. With the
// default policy that is split rule 3: an invocation with an end and under a minute left.
func (r *runner) handsOver() bool {
	return r.slices().ShouldHandOver(r.times(0))
}

// times is where this invocation stands, for the slice policy.
func (r *runner) times(sinceCheckpoint time.Duration) slice.Times {
	end, now := r.e.options.InvocationEnd, r.e.options.Clock.Now()
	return slice.Times{
		Elapsed: now.Sub(r.e.started), TimeLeft: end.Sub(now), Ends: !end.IsZero(), SinceCheckpoint: sinceCheckpoint,
	}
}

// continueNext ends this invocation's drive between two top-level steps, as its time runs low (split rule 3): the run
// stays running, its lease is let go as the drive ends, and a one-time wake starts the next invocation, which resumes
// it from its record.
func (r *runner) continueNext() flow {
	r.e.arm(slog.String("runId", r.run.ID), wakes.ForContinue(r.run.ID, r.e.options.Clock.Now()))
	return flow{kind: flowPause, status: store.RunRunning}
}

// handsOverSince asks the slice policy at a loop's page end, given how long ago its last checkpoint was written,
// whether this invocation hands the run over to the next.
func (r *runner) handsOverSince(sinceCheckpoint time.Duration) bool {
	return r.slices().ShouldHandOver(r.times(sinceCheckpoint))
}

// resumeLoop reads a loop's checkpoint back: nil and zero for a loop that has none.
func (r *runner) resumeLoop(ctx context.Context, book checkpoints.Book, path string) (*loop.Resume, int, error) {
	cp, ok, err := book.Checkpoint(ctx, r.run.ID, path)
	if err != nil || !ok {
		return nil, 0, err
	}
	items, err := book.Items(ctx, r.run.ID, path)
	if err != nil {
		return nil, 0, err
	}
	resume := &loop.Resume{Bookmark: cp.Bookmark, Results: make([]loop.Result, len(items))}
	if len(cp.Carried) > 0 {
		_ = json.Unmarshal(cp.Carried, &resume.Carried)
	}
	for i, item := range items {
		resume.Results[i].Key = item.Key
		_ = json.Unmarshal(item.Doc, &resume.Results[i].Value)
	}
	return resume, cp.Count, nil
}

// writeCheckpoint saves the inner results held so far, then the checkpoint with its batch of item results, so a
// checkpoint never points past a result that is not kept, and records loop.checkpoint with counts only.
func (r *runner) writeCheckpoint(ctx context.Context, a at, book checkpoints.Book, saved loop.Saved) error {
	for _, held := range r.takeHeld(a.path, false) {
		r.saveNow(held.path, held.res)
	}
	cp := checkpoints.Checkpoint{
		Run: r.run.ID, Loop: a.path, Bookmark: saved.Bookmark, Count: saved.Count,
		Status: checkpoints.Running,
	}
	if saved.Finished {
		cp.Status = checkpoints.Finished
	}
	if saved.Carried != nil {
		cp.Carried, _ = json.Marshal(saved.Carried)
	}
	items := make([]checkpoints.Item, len(saved.Results))
	for i, result := range saved.Results {
		items[i].Key = result.Key
		items[i].Doc, _ = json.Marshal(result.Value)
	}
	if err := book.Save(ctx, cp, items); err != nil {
		return fmt.Errorf("writing the checkpoint of loop %s: %w", a.path, err)
	}
	r.custom(a, events.NameLoopCheckpoint, map[string]any{
		"step": ref(a), "count": saved.Count, "items": len(saved.Results), "status": cp.Status,
	})
	r.indexMoved()
	return nil
}

// countItems counts the items a loop finished, those a checkpoint kept included.
func (r *runner) countItems(path string, host *loop.Host) {
	count := &ledger.Count{Total: -1}
	if host.Resume != nil {
		count.Finished = len(host.Resume.Results)
	}
	r.mu.Lock()
	if r.loops == nil {
		r.loops = map[string]*ledger.Count{}
	}
	r.loops[path] = count
	r.mu.Unlock()
	run := host.RunItem
	host.RunItem = func(ctx context.Context, prefix string, own *scope.Scope) bool {
		done := run(ctx, prefix, own)
		r.mu.Lock()
		defer r.mu.Unlock()
		if done {
			count.Finished++
		}
		return done
	}
}

// itemsLeft keeps how many items a loop has in all, from the items left as a page starts.
func (r *runner) itemsLeft(path string, left int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if count := r.loops[path]; count != nil && left >= 0 {
		count.Total = count.Finished + left
	}
}

// finishesIn says that a loop holds the step a person let finish and that step has not ended.
func (r *runner) finishesIn(path string) bool {
	if r.run.Finish == nil {
		return false
	}
	parked, _ := r.result(r.run.Finish.Step)
	return finishing.Pending(r.run.Finish, parked, path)
}

// onlyTheParkedItem drives a loop of a finishing run to the item that parked and no further. Items before it are read
// back from their saved results, an item that would start is passed over, and the loop pauses after the parked item.
func (r *runner) onlyTheParkedItem(a at, host *loop.Host, ended *groupsplit.First[flow]) {
	if !r.finishesIn(a.path) {
		return
	}
	host.RunItem = func(ctx context.Context, prefix string, own *scope.Scope) bool {
		inner := frame{scope: own, prefix: prefix, parent: a.span, fence: a.frame.fence}
		outcome := r.runSteps(ctx, inner, host.Step.Steps)
		if !finishing.Around(r.run.Finish, prefix) {
			return true
		}
		if outcome.kind == flowNext {
			outcome = flow{kind: flowPause, status: store.RunWaiting}
		}
		return ended.Next(outcome)
	}
}

// holding holds a done result of a loop's inner step for its checkpoint, by the innermost loop that holds; false when
// no loop holds the path, or the result is not done, so it is saved now. The caller holds r.mu.
func (r *runner) holding(path string, res store.StepResult) bool {
	if res.Status != events.StatusDone {
		return false
	}
	at := ""
	for loopPath := range r.holds {
		if strings.HasPrefix(path, loopPath+"/") && len(loopPath) > len(at) {
			at = loopPath
		}
	}
	if at == "" {
		return false
	}
	r.holds[at] = append(r.holds[at], heldStep{path: path, res: res})
	return true
}

// takeHeld gives the results a loop holds and empties its hold; ending also stops the loop holding.
func (r *runner) takeHeld(path string, ending bool) []heldStep {
	r.mu.Lock()
	defer r.mu.Unlock()
	held := r.holds[path]
	r.holds[path] = []heldStep{}
	if ending {
		delete(r.holds, path)
	}
	return held
}

// accessRead is the only access a loop's tool may have: a loop takes its items from a read tool.
const accessRead = "read"

// pagedSource gives a loop over a connector read tool its items, page by page, so the developer never sees a page: the
// tool's grant is checked as for any connector read step, a bookmark the far side refuses reads again from the start
// with loop.restarted recorded, and the items a checkpoint kept are left out of that read. A loop over a list in the
// context has no source.
func (r *runner) pagedSource(a at, host *loop.Host) error {
	if a.step.Tool == "" {
		return nil
	}
	reads := *a.step
	reads.Connection, _, _ = strings.Cut(a.step.Tool, "/")
	reads.Access = accessRead
	err := grant.Refusal(r.planAround(a.path), &reads)
	var tool connections.Tool
	if err == nil {
		tool, err = grant.Tool(r.e.options.Tools, &reads)
	}
	if err == nil && r.e.options.Connector == nil {
		err = fmt.Errorf("%w: loop %s reads tool %s, but this guard calls no connector", grant.ErrToolRefused, a.path,
			a.step.Tool)
	}
	if err != nil {
		return err
	}
	input, _ := a.input.(map[string]any)
	source, err := paged.FromTool(tool, r.e.options.Connector.Call, input, a.step.ItemKey, r.e.options.PageSize)
	if err != nil {
		return fmt.Errorf("loop %s over tool %s: %w", a.path, a.step.Tool, err)
	}
	source.Restarted = func(string) {
		r.custom(a, events.NameLoopRestarted, map[string]any{"step": ref(a), "tool": a.step.Tool})
	}
	if host.Resume != nil {
		for _, result := range host.Resume.Results {
			source.Given(result.Key)
		}
	}
	host.Source = source
	return nil
}

// runResearch runs a research step (B16): rounds of its split, its branch once per small question in lanes under its
// deadline, and its join, until the join answers or a cap or the budget ends it. A failed or late branch is a named
// gap given to the join; a failed split or join fails the step. Each round records research.round.
func (r *runner) runResearch(ctx context.Context, a at) flow {
	if len(a.step.Steps) != 3 {
		return flow{kind: flowFail, message: "step " + a.path + ": " + research.ErrShape.Error()}
	}
	out, err := research.Run(ctx, r.researchDrive(a))
	if err != nil {
		var own *stepEnded
		if errors.As(err, &own) {
			return own.outcome
		}
		return flow{kind: flowFail, message: "step " + a.path + ": " + err.Error()}
	}
	return flow{output: research.Plain(out)}
}

// researchDrive is a research step's rounds as the research package runs them, its split, branch and join run as this
// run's own steps.
func (r *runner) researchDrive(a at) research.Research {
	s := researching{r: r, a: a, untrusted: a.frame.scope.ReadsUntrusted(a.step.Reads)}
	if len(a.step.Reads) > 0 {
		s.question, _ = a.frame.scope.Lookup(a.step.Reads[0])
	}
	return research.Research{
		Rounds: a.step.Rounds, Branches: a.step.Branches, Within: a.step.BranchWithin.Value,
		Lanes: r.slices().LanesAllowed(slice.LoopRef{Path: a.path}, slice.LaneSignals{ItemsLeft: -1}),
		Split: s.split, Branch: s.branch, Join: s.join,
		Spent: func() bool { return r.budgetStopped() != "" },
		Told:  s.told,
	}
}

// researching is one research step as its rounds run: the question it reads and whether that is untrusted.
type researching struct {
	r         *runner
	a         at
	question  any
	untrusted bool
}

// one runs one of the step's own steps on its own context and gives its output, or a stepEnded when it did not go on.
func (s researching) one(ctx context.Context, prefix string, own *scope.Scope, step plan.Step) (any, error) {
	f := frame{scope: own, prefix: prefix, parent: s.a.span, fence: s.a.frame.fence}
	outcome := s.r.runSteps(ctx, f, []plan.Step{step})
	if outcome.kind != flowNext {
		return nil, &stepEnded{outcome: outcome}
	}
	value, _ := own.Lookup(step.ID)
	return value, nil
}

func (s researching) asked(round int) *scope.Scope {
	own := s.a.frame.scope.Child()
	own.Set(research.NameQuestion, s.question, s.untrusted)
	own.Set(research.NameRound, round, false)
	return own
}

func (s researching) roundPath(round int) string { return s.a.path + "/r" + strconv.Itoa(round) }

func (s researching) split(ctx context.Context, round int, previous any) ([]string, error) {
	own := s.asked(round)
	own.Set(research.NamePrevious, previous, true)
	value, err := s.one(ctx, s.roundPath(round), own, s.a.step.Steps[0])
	if err != nil {
		return nil, err
	}
	return research.QuestionsOf(value), nil
}

func (s researching) branch(ctx context.Context, round int, key, small string) (any, error) {
	own := s.a.frame.scope.Child()
	own.Set(loop.NameItem, small, true)
	return s.one(ctx, s.roundPath(round)+"/"+loop.Segment(key), own, s.a.step.Steps[1])
}

func (s researching) join(
	ctx context.Context, round int, answers []research.Answer, gaps []research.Gap,
) (research.Joined, error) {
	own := s.asked(round)
	own.Set(research.NameAnswers, research.Plain(answers), true)
	own.Set(research.NameGaps, research.Plain(gaps), true)
	value, err := s.one(ctx, s.roundPath(round), own, s.a.step.Steps[2])
	if err != nil {
		return research.Joined{}, err
	}
	return research.JoinedOf(value), nil
}

func (s researching) told(round research.Round) {
	s.r.custom(s.a, events.NameResearchRound, map[string]any{
		keyStep: ref(s.a), "round": round.Number, "branches": round.Branches, "answered": round.Answered,
		"gaps": research.Plain(round.Gaps), "outcome": round.Outcome,
	})
}

// stepEnded carries a split, branch or join that did not go on: a branch's becomes a gap with its sentence, a split's
// or join's ends the research step as that step ended.
type stepEnded struct{ outcome flow }

func (e *stepEnded) Error() string {
	if e.outcome.message != "" {
		return e.outcome.message
	}
	return "the step did not finish"
}

func (r *runner) stepAt(path string) *plan.Step { return planpath.StepAt(r.top, path) }

func (r *runner) levelsOf(path string) []string { return planpath.Levels(r.top, path) }

func (r *runner) boundCandidates(approvalPath, binds string) []string {
	return planpath.Candidates(r.top, approvalPath, binds)
}

func (r *runner) approvalsBinding(writePath string) []string {
	return planpath.Approvals(r.top, writePath)
}

func parentPath(path string) string { return planpath.Parent(path) }

// builtinCaller is the run a built-in baori tool is called for: its tenant, its agent and its id.
func (r *runner) builtinCaller() builtin.Caller {
	return builtin.Caller{Tenant: r.run.Tenant, Agent: r.top.Agent, Run: r.run.ID}
}
