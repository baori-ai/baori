package branchrun_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/branchrun"
	"github.com/baori-ai/baori/runtime/internal/engine/fence"
	"github.com/baori-ai/baori/runtime/internal/engine/listening"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
)

// The run and the group of every test, and the outcomes a child splits for time and a group pauses with.
const (
	runA      = "run-a"
	both      = "both"
	outSplit  = "split"
	outAway   = "away"
	outUnread = "unread"
)

// errFailing is the failure of a store that is down.
var errFailing = errors.New("the store is down")

// standing is a clock that stands at noon; a sleep waits until its context ends, so no lease is renewed.
type standing struct{}

func (standing) Now() time.Time { return time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC) }

func (standing) Sleep(ctx context.Context, _ time.Duration) error {
	<-ctx.Done()
	return ctx.Err()
}

// countingIDs gives a new id each time.
type countingIDs struct{ given atomic.Int32 }

func (c *countingIDs) Hex(int) string { return strconv.Itoa(int(c.given.Add(1))) }

// invoker counts the branch wakes it starts, or refuses each one.
type invoker struct {
	mu      sync.Mutex
	started int
	refuse  bool
}

func (i *invoker) Invoke(context.Context, wakes.Wake) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.refuse {
		return errors.New("the invoke was refused")
	}
	i.started++
	return nil
}

func (i *invoker) count() int {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.started
}

// read is a read tool step.
func read(id string) plan.Step {
	return plan.Step{ID: id, Kind: plan.KindTool, Tool: "t", Access: "read"}
}

// fakeRun is run-a as the branches reach it: its plan, its results and the arms over a memory store.
type fakeRun struct {
	mu      sync.Mutex
	run     store.Run
	top     *plan.Plan
	saved   map[string]store.StepResult
	arms    branchrun.Arms
	logs    *bytes.Buffer
	drive   func(ctx context.Context, group string)
	failure error
	drops   int
	nexts   int
}

func (f *fakeRun) Record() *store.Run   { return &f.run }
func (f *fakeRun) Top() *plan.Plan      { return f.top }
func (f *fakeRun) Arms() branchrun.Arms { return f.arms }
func (f *fakeRun) Failed() error        { return f.failure }
func (f *fakeRun) Lock() func()         { return func() {} }
func (f *fakeRun) Drop(context.Context) { f.drops++ }
func (f *fakeRun) Next()                { f.nexts++ }

func (f *fakeRun) Result(path string) (store.StepResult, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	res, ok := f.saved[path]
	return res, ok
}

func (f *fakeRun) Keep(path string, res store.StepResult) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.saved[path] = res
}

func (f *fakeRun) Drive(ctx context.Context, group string) {
	if f.drive != nil {
		f.drive(ctx, group)
	}
}

// newRun is run-a holding a parallel group both of the given branches, entered, with the invocation seam given.
func newRun(seam *invoker, branches ...plan.Step) *fakeRun {
	held := memory.New()
	logs := &bytes.Buffer{}
	arms := branchrun.Arms{
		Store: held, Wakes: &wakestest.Recorder{}, Clock: standing{}, IDs: &countingIDs{},
		Logger: slog.New(slog.NewTextHandler(logs, nil)),
	}
	if seam != nil {
		arms.Invoker = seam
	}
	top := &plan.Plan{Steps: []plan.Step{{ID: both, Kind: plan.KindParallel, Steps: branches}}}
	r := &fakeRun{
		run: store.Run{ID: runA, Status: store.RunRunning}, top: top, arms: arms, logs: logs,
		saved: map[string]store.StepResult{both: {Status: store.StepRunning, Attempt: 1}},
	}
	_ = held.CreateRun(store.Run{ID: runA, Status: store.RunRunning})
	_ = held.SaveStep(runA, both, store.StepResult{Status: store.StepRunning, Attempt: 1})
	return r
}

// save saves a step result of run-a to the store, as another invocation does.
func (f *fakeRun) save(path, status string) {
	_ = f.arms.Store.(*memory.Store).SaveStep(runA, path, store.StepResult{Status: status, Attempt: 1})
}

// fakeGroup is the group both of a fake run; each child gives what child says, "done" by default.
type fakeGroup struct {
	*fakeRun
	fence *fence.Fence
	child func(ctx context.Context, i int) string
	ran   sync.Map
}

func groupOf(r *fakeRun) *fakeGroup {
	return &fakeGroup{fakeRun: r, fence: fence.New(nil)}
}

func (g *fakeGroup) At() (string, *plan.Step)                      { return both, &g.top.Steps[0] }
func (g *fakeGroup) Fence() *fence.Fence                           { return g.fence }
func (g *fakeGroup) Ends(o string) bool                            { return o == "fail" || o == "stop" }
func (g *fakeGroup) SplitForTime(o string) bool                    { return o == outSplit }
func (g *fakeGroup) Away() string                                  { return outAway }
func (g *fakeGroup) Unread(context.Context, error) string          { return outUnread }
func (g *fakeGroup) Joined(_ context.Context, all []string) string { return strings.Join(all, ",") }

func (g *fakeGroup) Child(ctx context.Context, i int) string {
	g.ran.Store(i, ctx)
	if g.child == nil {
		return "done"
	}
	return g.child(ctx, i)
}

func (g *fakeGroup) Settle(_ context.Context, _ int, outcome string, work *listening.Siblings) string {
	work.Done()
	return outcome
}

// contextOf is the context child i ran in, nil when it did not run.
func (g *fakeGroup) contextOf(i int) context.Context {
	ctx, ok := g.ran.Load(i)
	if !ok {
		return nil
	}
	return ctx.(context.Context)
}
