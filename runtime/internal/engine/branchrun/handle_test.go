package branchrun_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/branchrun"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
)

func branchWake(t *testing.T, run string, branch int) string {
	t.Helper()
	wake, err := wakes.ForBranch(wakes.BranchKey{Run: run, Group: both, Branch: branch}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return wake.Name
}

func opening(r *fakeRun, err error) func(string) (*fakeRun, error) {
	return func(string) (*fakeRun, error) { return r, err }
}

func handle(t *testing.T, r *fakeRun, branch int) error {
	t.Helper()
	return branchrun.Handle(context.Background(), branchWake(t, runA, branch), opening(r, nil))
}

func TestAWakeNamingNoBranchOfThisWorkspaceIsRefused(t *testing.T) {
	r := newRun(&invoker{}, read("b0"), read("b1"))
	notEntered := newRun(&invoker{}, read("b0"), read("b1"))
	delete(notEntered.saved, both)
	gone := opening(nil, fmt.Errorf("loading: %w", store.ErrNotFound))
	refused := map[string]error{
		"not a branch wake":   branchrun.Handle(context.Background(), "deliver-run-a-1", opening(r, nil)),
		"another run":         branchrun.Handle(context.Background(), branchWake(t, "run-b", 0), gone),
		"another branch":      handle(t, r, 2),
		"a group not entered": handle(t, notEntered, 0),
	}
	for what, err := range refused {
		if !errors.Is(err, branchrun.ErrRefused) {
			t.Errorf("a wake naming %s gave %v, want it refused", what, err)
		}
	}
	broken := branchrun.Handle(context.Background(), branchWake(t, runA, 0), opening(nil, errFailing))
	if !errors.Is(broken, errFailing) {
		t.Errorf("a run that could not be loaded gave %v", broken)
	}
}

func TestABranchOfAnEndedRunOrWithASavedEndOrKeptHereChangesNothing(t *testing.T) {
	ended := newRun(&invoker{}, read("b0"), read("b1"))
	ended.run.Status = store.RunCompleted
	saved := newRun(&invoker{}, read("b0"), read("b1"))
	saved.save("both.b0", events.StatusDone)
	kept := newRun(&invoker{}, read("b0"), read("b1"))
	if _, err := kept.arms.Store.ClaimUnique("branch:parent", []string{runA, both, "0"}, "parent"); err != nil {
		t.Fatal(err)
	}
	for name, r := range map[string]*fakeRun{"an ended run": ended, "a saved end": saved, "a branch kept here": kept} {
		driven := false
		r.drive = func(context.Context, string) { driven = true }
		if err := handle(t, r, 0); err != nil || driven {
			t.Errorf("%s gave %v and drove %v", name, err, driven)
		}
	}
}

func TestABranchAnotherInvocationHoldsIsLeftToIt(t *testing.T) {
	r := newRun(&invoker{}, read("b0"), read("b1"))
	name := branchWake(t, runA, 0)
	lease := store.Lease{Scope: branchrun.Lease, Key: name, Holder: "other", Until: standing{}.Now().Add(time.Hour)}
	if _, _, err := r.arms.Store.TakeLease(lease, standing{}.Now()); err != nil {
		t.Fatal(err)
	}
	driven := false
	r.drive = func(context.Context, string) { driven = true }
	if err := branchrun.Handle(context.Background(), name, opening(r, nil)); err != nil || driven {
		t.Errorf("the held branch gave %v and drove %v", err, driven)
	}
}

func TestTheLastBranchToEndArmsOneContinueWakeAndLetsItsLeaseGo(t *testing.T) {
	r := newRun(&invoker{}, read("b0"), read("b1"))
	r.save("both.b1", events.StatusDone)
	r.drive = func(ctx context.Context, group string) {
		if focused := branchrun.FocusOf(ctx); focused == nil || focused.Group != group || focused.Index != 0 {
			t.Errorf("the drive was not focused on the branch: %+v", focused)
		}
		r.save("both.b0", events.StatusDone)
	}
	if err := handle(t, r, 0); err != nil || r.nexts != 1 || r.drops != 1 {
		t.Errorf("the branch gave %v, armed %d continue wakes and dropped %d", err, r.nexts, r.drops)
	}
	if err := handle(t, r, 0); err != nil || r.nexts != 1 {
		t.Errorf("a duplicate delivery gave %v and armed %d continue wakes", err, r.nexts)
	}
}

func TestABranchEndingBeforeItsSiblingArmsNoContinueWake(t *testing.T) {
	r := newRun(&invoker{}, read("b0"), read("b1"))
	r.drive = func(context.Context, string) { r.save("both.b0", events.StatusDone) }
	if err := handle(t, r, 0); err != nil || r.nexts != 0 {
		t.Errorf("the branch gave %v and armed %d continue wakes", err, r.nexts)
	}
}

func TestABranchThatSplitForTimeIsStartedAgain(t *testing.T) {
	seam := &invoker{}
	r := newRun(seam, read("b0"), read("b1"))
	r.drive = func(ctx context.Context, _ string) {
		focused := branchrun.FocusOf(ctx)
		focused.Reached, focused.Again = true, true
	}
	if err := handle(t, r, 0); err != nil || seam.count() != 1 {
		t.Errorf("the branch gave %v and started %d wakes", err, seam.count())
	}
}

func TestADriveThatMetAStoreFailureReportsIt(t *testing.T) {
	r := newRun(&invoker{}, read("b0"), read("b1"))
	r.failure = errFailing
	if err := handle(t, r, 0); !errors.Is(err, errFailing) {
		t.Errorf("the branch gave %v", err)
	}
}

// endingStore answers that the branch b0 is running the given number of times, then that it is done, and fails or
// answers the group as told.
type endingStore struct {
	branchrun.Store
	running atomic.Int32
	group   store.StepResult
	fail    error
	claims  error
}

func (s *endingStore) Step(_, path string) (store.StepResult, error) {
	if path == both {
		return s.group, s.fail
	}
	if s.running.Add(-1) >= 0 {
		return store.StepResult{Status: store.StepRunning}, nil
	}
	return store.StepResult{Status: events.StatusDone}, nil
}

func (s *endingStore) ClaimUnique(tool string, key []string, holder string) (bool, error) {
	if tool == "branch:joined" && s.claims != nil {
		return false, s.claims
	}
	return s.Store.ClaimUnique(tool, key, holder)
}

func TestABranchThatEndedWhileItsLeaseWasTakenIsNotDriven(t *testing.T) {
	r := newRun(&invoker{}, read("b0"), read("b1"))
	ending := &endingStore{Store: r.arms.Store}
	ending.running.Store(1)
	r.arms.Store = ending
	driven := false
	r.drive = func(context.Context, string) { driven = true }
	if err := handle(t, r, 0); err != nil || driven {
		t.Errorf("the branch gave %v and drove %v", err, driven)
	}
}

func TestAJoinThatCannotReadOrClaimTheGroupReportsIt(t *testing.T) {
	cases := map[string]struct {
		ending *endingStore
		nexts  int
	}{
		"a group read that failed": {&endingStore{fail: errFailing}, 1},
		"a claim that failed": {&endingStore{
			group: store.StepResult{Status: store.StepRunning}, claims: errFailing,
		}, 1},
	}
	for name, tc := range cases {
		ending := tc.ending
		r := newRun(&invoker{}, read("b0"), read("b1"))
		ending.Store = r.arms.Store
		ending.running.Store(2)
		r.arms.Store = ending
		if err := handle(t, r, 0); !errors.Is(err, errFailing) || r.nexts != tc.nexts {
			t.Errorf("%s gave %v and armed %d continue wakes", name, err, r.nexts)
		}
	}
	ended := newRun(&invoker{}, read("b0"), read("b1"))
	endedStore := &endingStore{Store: ended.arms.Store, group: store.StepResult{Status: events.StatusDone}}
	endedStore.running.Store(2)
	ended.arms.Store = endedStore
	if err := handle(t, ended, 0); err != nil || ended.nexts != 0 {
		t.Errorf("a group that already ended gave %v and armed %d continue wakes", err, ended.nexts)
	}
}

// renewing is a clock whose first sleep returns at once and whose later sleeps wait until their context ends; again
// is closed as the second sleep starts, once the lease was renewed or lost.
type renewing struct {
	slept atomic.Int32
	again chan struct{}
}

func newRenewing() *renewing { return &renewing{again: make(chan struct{})} }

func (c *renewing) Now() time.Time { return standing{}.Now() }

func (c *renewing) Sleep(ctx context.Context, _ time.Duration) error {
	if c.slept.Add(1) == 1 {
		return nil
	}
	close(c.again)
	<-ctx.Done()
	return ctx.Err()
}

// losingStore takes the first lease and refuses every renewal.
type losingStore struct {
	branchrun.Store
	taken atomic.Int32
}

func (s *losingStore) TakeLease(lease store.Lease, now time.Time) (store.Lease, bool, error) {
	if s.taken.Add(1) > 1 {
		return store.Lease{}, false, nil
	}
	return s.Store.TakeLease(lease, now)
}

// unleasing fails every take of a lease after the first so many.
type unleasing struct {
	branchrun.Store
	first int32
	taken atomic.Int32
}

func (s *unleasing) TakeLease(lease store.Lease, now time.Time) (store.Lease, bool, error) {
	if s.taken.Add(1) > s.first {
		return store.Lease{}, false, errFailing
	}
	return s.Store.TakeLease(lease, now)
}

// A branch whose place or lease cannot be read may be another invocation's: it is not driven, and its check wakes it.
//
// @obligation AC-31
func TestAC31ABranchWhosePlaceOrLeaseCannotBeReadIsLeftToItsCheck(t *testing.T) {
	for name, over := range map[string]func(branchrun.Store) branchrun.Store{
		"its place": func(s branchrun.Store) branchrun.Store { return deafStore{s, []string{"branch:parent"}} },
		"its lease": func(s branchrun.Store) branchrun.Store { return &unleasing{Store: s} },
	} {
		r := newRun(&invoker{}, read("b0"), read("b1"))
		r.arms.Store = over(r.arms.Store)
		driven := false
		r.drive = func(context.Context, string) { driven = true }
		err := handle(t, r, 0)
		checks := len(r.arms.Wakes.(*wakestest.Recorder).Of(wakestest.VerbOnce))
		if !errors.Is(err, errFailing) || driven || checks != 1 {
			t.Errorf("with %s unread it gave %v, drove %v and armed %d checks", name, err, driven, checks)
		}
	}
}

// ticking is a clock each sleep moves on by its length, until its context ends.
type ticking struct {
	mu  sync.Mutex
	now time.Time
}

func (c *ticking) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *ticking) Sleep(ctx context.Context, d time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	return ctx.Err()
}

// A renewal that cannot reach the store does not cut the branch off at once: the lease still stands until its term is
// about to end, and only then is the drive stopped, as one that lost its lease.
//
// @obligation AC-31
func TestAC31ARenewalThatFailsStopsTheBranchOnlyAsItsTermEnds(t *testing.T) {
	r := newRun(&invoker{}, read("b0"), read("b1"))
	clock := &ticking{now: standing{}.Now()}
	failing := &unleasing{Store: r.arms.Store, first: 1}
	r.arms.Clock, r.arms.Store = clock, failing
	lost := false
	r.drive = func(ctx context.Context, _ string) {
		<-ctx.Done()
		lost = branchrun.Lost(ctx)
	}
	if err := handle(t, r, 0); err != nil || !lost || failing.taken.Load() != 3 {
		t.Errorf("the branch gave %v, lost its lease %v after %d takes", err, lost, failing.taken.Load())
	}
}

func TestALeaseRenewedWhileTheBranchDrivesAndOneLostStopsTheDrive(t *testing.T) {
	kept := newRun(&invoker{}, read("b0"), read("b1"))
	clock := newRenewing()
	kept.arms.Clock = clock
	kept.drive = func(context.Context, string) { <-clock.again }
	if err := handle(t, kept, 0); err != nil {
		t.Errorf("a renewed lease gave %v", err)
	}
	lost := newRun(&invoker{}, read("b0"), read("b1"))
	lost.arms.Clock, lost.arms.Store = newRenewing(), &losingStore{Store: lost.arms.Store}
	stopped := false
	lost.drive = func(ctx context.Context, _ string) {
		<-ctx.Done()
		stopped = true
	}
	if err := handle(t, lost, 0); err != nil || !stopped {
		t.Errorf("a lost lease gave %v and stopped the drive %v", err, stopped)
	}
}
