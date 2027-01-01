package engine

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/branchrun"
	"github.com/baori-ai/baori/runtime/internal/engine/split"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

// supersedingRuling is how the branch entry cites the ruling that closed it.
const supersedingRuling = "the 2026-11-28 ruling OQ-A of change 01M8HT3D7RWRDKE506V8H6E9JV, which cites OQ11, " +
	"decisions:2004 (Q-B2-c) and Q7"

// readDebt reads one tech-debt entry from the repository docs.
func readDebt(t *testing.T, id string) string {
	t.Helper()
	path := filepath.Join("..", "..", "..", "docs", "instructions", "tech-debt", id+".md")
	body, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatalf("read %s: %v", id, err)
	}
	return string(body)
}

// AC-29 (LW-09), as ruling OQ-A of change 01M8HT3D7RWRDKE506V8H6E9JV superseded OQ11: on a server parallel branches
// still run in one process, so split.Branches answers continue; the branch entry is closed citing the new ruling, and
// the group entry stays closed by the OQ10 group time split (decisions:2019 narrowed).
func TestAC29BranchesStayInOneProcessOnAServerAndTheGroupEntryIsClosedByOQ10(t *testing.T) {
	for _, branches := range []int{1, 2, 16} {
		if got := split.Branches(split.Group{Branches: branches}); got.Split {
			t.Errorf("%d branches split on a server: %+v", branches, got)
		}
	}
	group := readDebt(t, "TD-01M7RTMKES728NFX6W0BXQD37J")
	for _, want := range []string{`status: "closed"`, "decisions:2019", "OQ10", "01M8H38H04P9R43F3F1S7BHCNW"} {
		if !strings.Contains(group, want) {
			t.Errorf("the group entry does not hold %q", want)
		}
	}
}

// Both entries name the decision they were ruled under: the branch entry, now closed, still cites decisions:2004, and
// the group entry, closed by OQ10, still cites decisions:2019. The name is kept for the SD-10 proof that runs it.
//
// @obligation SD-10
func TestAC31BranchAndGroupSplitEntriesStayOpenUnderTheirDecisions(t *testing.T) {
	cites := map[string]string{
		"TD-01M7RJKX75YT0FHAH0CJG0KV90": "decisions:2004", "TD-01M7RTMKES728NFX6W0BXQD37J": "decisions:2019",
	}
	for id, cite := range cites {
		if body := readDebt(t, id); !strings.Contains(body, cite) {
			t.Errorf("%s does not cite %s", id, cite)
		}
	}
}

// AC-16 (SV-24): the branch entry is closed citing the ruling that supersedes OQ11 and names its proving tests.
//
// @obligation SV-24
// @obligation AC-16
func TestAC16TheBranchEntryIsClosedCitingTheRulingThatCitesOQ11(t *testing.T) {
	branch := readDebt(t, "TD-01M7RJKX75YT0FHAH0CJG0KV90")
	for _, want := range []string{
		`status: "closed"`, supersedingRuling, "TestAC13ABranchInvocationDrivesOnlyItsOwnChildAndTheLastToEndArmsOne",
		"TestAC65ParallelBranchesStayInOneProcessOnAServer",
	} {
		if !strings.Contains(branch, want) {
			t.Errorf("the branch entry does not hold %q", want)
		}
	}
}

// refusing is an engine on a store holding one running run whose parallel group of two tool branches was entered.
func refusing(t *testing.T, invoker wakes.Invoker) (*Engine, store.Store) {
	t.Helper()
	held := memory.New()
	body := `{"plan":1,"agent":"demo","version":"1.0.0","input":{},"steps":[{"id":"both","kind":"parallel","steps":[` +
		`{"id":"b0","kind":"tool","tool":"t","access":"read"},{"id":"b1","kind":"tool","tool":"t","access":"read"}]}]}`
	if err := held.CreateRun(store.Run{ID: "run-a", Status: store.RunRunning, Plan: []byte(body)}); err != nil {
		t.Fatal(err)
	}
	if err := held.SaveStep("run-a", "both", store.StepResult{Status: store.StepRunning, Attempt: 1}); err != nil {
		t.Fatal(err)
	}
	return New(Options{Store: held, BranchWakes: invoker, Logger: slog.New(slog.DiscardHandler)}), held
}

// countingInvoker counts the branch wakes it starts, or refuses each one.
type countingInvoker struct {
	started int
	refuse  bool
}

func (c *countingInvoker) Invoke(context.Context, wakes.Wake) error {
	if c.refuse {
		return errors.New("the invoke was refused")
	}
	c.started++
	return nil
}

func branchWake(t *testing.T, run, group string, branch int) string {
	t.Helper()
	wake, err := wakes.ForBranch(wakes.BranchKey{Run: run, Group: group, Branch: branch}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return wake.Name
}

// AC-15 (SV-23): a branch wake naming a run this workspace's store does not hold, as another run or another
// workspace's run is, is refused, and so is one naming no group or branch of the run that runs in its own invocation.
//
// @obligation SV-23
// @obligation AC-15
func TestAC15ABranchPayloadNamingAnotherRunOrWorkspaceIsRefused(t *testing.T) {
	ours, _ := refusing(t, &countingInvoker{})
	other, _ := refusing(t, &countingInvoker{})
	other.options.Store = memory.New()
	refused := map[string]error{
		"another workspace": other.HandleBranch(context.Background(), branchWake(t, "run-a", "both", 0)),
		"another run":       ours.HandleBranch(context.Background(), branchWake(t, "run-b", "both", 0)),
		"another group":     ours.HandleBranch(context.Background(), branchWake(t, "run-a", "elsewhere", 0)),
		"another branch":    ours.HandleBranch(context.Background(), branchWake(t, "run-a", "both", 2)),
		"not a branch wake": ours.HandleBranch(context.Background(), "deliver-run-a-1"),
	}
	for what, err := range refused {
		if !errors.Is(err, branchrun.ErrRefused) {
			t.Errorf("a wake naming %s gave %v, want it refused", what, err)
		}
	}
}

// awayOf sends the branches of the group "both" of run-a away once, as a drive entering the group does.
func awayOf(t *testing.T, e *Engine) []bool {
	t.Helper()
	r, err := e.load("run-a")
	if err != nil {
		t.Fatal(err)
	}
	group := branching{acting: acting{r}, a: at{step: r.stepAt("both"), path: "both"}}
	away, err := branchrun.SendAway(context.Background(), group)
	if err != nil {
		t.Fatal(err)
	}
	return away
}

// A branch whose wake cannot be started through the invocation seam is not away: it runs in the group's own
// invocation.
func TestABranchWhoseWakeCannotStartRunsInTheGroupsOwnInvocation(t *testing.T) {
	e, _ := refusing(t, &countingInvoker{refuse: true})
	if away := awayOf(t, e); away[0] || away[1] {
		t.Errorf("branches whose wake failed are away: %v", away)
	}
}

// AC-14 (SV-23): a group entered again, as a resume of its paused run does, arms no branch armed before, so no
// branch is started twice by its parent; the branches stay away.
func TestAC14AGroupEnteredAgainArmsNoBranchArmedBefore(t *testing.T) {
	invoker := &countingInvoker{}
	e, _ := refusing(t, invoker)
	first, again := awayOf(t, e), awayOf(t, e)
	if invoker.started != 2 || !first[0] || !first[1] || !again[0] || !again[1] {
		t.Errorf("entering twice started %d wakes, away %v then %v; want 2, every branch away", invoker.started,
			first, again)
	}
}

// stillClock is the injected clock of the race proofs: its time stands, and a sleep lasts until its context ends, so
// no lease is renewed and no wait passes while the racers meet.
type stillClock struct{}

func (stillClock) Now() time.Time { return time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC) }

func (stillClock) Sleep(ctx context.Context, _ time.Duration) error {
	<-ctx.Done()
	return ctx.Err()
}

// barrier lets its first two callers on only together.
type barrier struct {
	arrived sync.WaitGroup
	count   atomic.Int32
}

func newBarrier() *barrier {
	b := &barrier{}
	b.arrived.Add(2)
	return b
}

func (b *barrier) meet() {
	if b.count.Add(1) <= 2 {
		b.arrived.Done()
		b.arrived.Wait()
	}
}

// meetingStore holds every branch lease take at the barrier, so two invocations reach the claim at once.
type meetingStore struct {
	store.Store
	at *barrier
}

func (s meetingStore) TakeLease(lease store.Lease, now time.Time) (store.Lease, bool, error) {
	if lease.Scope == branchrun.Lease {
		s.at.meet()
	}
	return s.Store.TakeLease(lease, now)
}

// racing is a store, a worker and the continue wakes armed, shared by the invocations of one race.
type racing struct {
	held  store.Store
	stub  *workertest.Stub
	armed *wakestest.Recorder
}

func (rc racing) engine(held store.Store) *Engine {
	return New(Options{
		Store: held, Worker: rc.stub, Hub: events.NewHub(), Mode: ModeLive, Wakes: rc.armed, BranchWakes: &countingInvoker{},
		Clock: stillClock{}, Logger: slog.New(slog.DiscardHandler),
	})
}

// awayRun starts a parallel group of two tool branches whose branches go away, and gives the run.
func (rc racing) awayRun(t *testing.T) string {
	t.Helper()
	parent := rc.engine(rc.held)
	defer parent.Close()
	body := `{"plan":1,"agent":"demo","version":"1.0.0","input":{},"steps":[{"id":"both","kind":"parallel","steps":[` +
		`{"id":"b0","kind":"tool","tool":"t","access":"read"},{"id":"b1","kind":"tool","tool":"t","access":"read"}]}]}`
	p, err := plan.Decode(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	runID, err := parent.Start(StartRequest{Plan: p})
	if err != nil {
		t.Fatal(err)
	}
	parent.Wait()
	return runID
}

// race handles the two wakes at once, each in an invocation of its own on the given store.
func (rc racing) race(t *testing.T, held store.Store, names ...string) {
	t.Helper()
	var both sync.WaitGroup
	for _, name := range names {
		both.Go(func() {
			e := rc.engine(held)
			defer e.Close()
			if err := e.HandleBranch(context.Background(), name); err != nil {
				t.Error(err)
			}
			e.Wait()
		})
	}
	both.Wait()
}

func newRacing() racing {
	return racing{held: memory.New(), stub: workertest.New(), armed: &wakestest.Recorder{}}
}

// AC-14 (SV-23): two deliveries of one branch wake reaching the branch's claim at once drive it once.
func TestAC14TwoDeliveriesOfOneBranchWakeAtOnceDriveTheBranchOnce(t *testing.T) {
	rc := newRacing()
	runID := rc.awayRun(t)
	name := branchWake(t, runID, "both", 0)
	rc.race(t, meetingStore{Store: rc.held, at: newBarrier()}, name, name)
	if got := len(rc.stub.CallsTo(workertest.EndpointExecute, "both.b0")); got != 1 {
		t.Errorf("two deliveries at once ran the branch %d times, want once", got)
	}
}

// AC-13 (SV-22): the two last branches of a group ending at once arm exactly one continue wake between them.
func TestAC13TwoLastBranchesEndingAtOnceArmExactlyOneContinueWake(t *testing.T) {
	rc := newRacing()
	runID := rc.awayRun(t)
	ending := newBarrier()
	together := workertest.Script{Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
		ending.meet()
		return wire.ExecuteResponse{Output: map[string]any{}}, nil
	}}
	rc.stub.On("both.b0", together)
	rc.stub.On("both.b1", together)
	rc.race(t, rc.held, branchWake(t, runID, "both", 0), branchWake(t, runID, "both", 1))
	continued := 0
	for _, call := range rc.armed.Of(wakestest.VerbOnce) {
		if strings.HasPrefix(call.Wake.Name, "continue-") {
			continued++
		}
	}
	if continued != 1 {
		t.Errorf("two branches ending at once armed %d continue wakes, want one", continued)
	}
}
