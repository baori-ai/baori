package control_test

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/control"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

var errBroken = errors.New("broken")

const (
	operator       = "ops"
	firstApproval  = "ap_1"
	secondApproval = "ap_2"
	stopName       = "Stop"
	stoppedBy      = "Stop by ops"
	firstRun       = "run_a"
)

type verdicts map[string]seams.Verdict

func (v verdicts) Verdict(column string) (seams.Verdict, error) {
	found, ok := v[column]
	if !ok {
		return seams.Verdict{}, errBroken
	}
	return found, nil
}

func all(outcome string) verdicts {
	made := verdicts{}
	for _, column := range []string{
		seams.ColumnNewRuns, seams.ColumnRunningWork, seams.ColumnParkedRuns, seams.ColumnSchedules, seams.ColumnTickets,
	} {
		made[column] = seams.Verdict{Outcome: outcome, Name: stopName, Who: operator, Sentence: "refused"}
	}
	return made
}

func TestFR8TheGateRefusesQueuesOrStartsANewRun(t *testing.T) {
	for _, c := range []struct {
		name          string
		gate          control.Gate
		atOnce, start bool
		queued        bool
	}{
		{"no controls", control.New(nil), false, false, false},
		{"pause", control.New(all(seams.OutcomeQueue)), false, false, true},
		{"stop", control.New(all(seams.OutcomeRefuse)), false, true, false},
		{"emergency stop", control.New(all(seams.OutcomeRefuseAtOnce)), true, true, false},
		{"an unread state", control.New(verdicts{}), true, true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			atOnce := c.gate.AtOnce()
			queued, err := c.gate.Start()
			if (atOnce != nil) != c.atOnce || (err != nil) != c.start || queued != c.queued {
				t.Errorf("got %v, %v, queued %v", atOnce, err, queued)
			}
			if err != nil && !errors.Is(err, control.ErrControlled) {
				t.Errorf("the refusal %v is not ErrControlled", err)
			}
		})
	}
}

func TestFR16TheCheckpointStopsOrHoldsAndAnUnreadStateLetsTheStepGoOn(t *testing.T) {
	for outcome, stops := range map[string]bool{
		seams.OutcomeStop: true, seams.OutcomeHold: true, seams.OutcomeFinish: false,
	} {
		if _, got := control.New(all(outcome)).Checkpoint(); got != stops {
			t.Errorf("%s stops: %v", outcome, got)
		}
	}
	if _, stops := control.New(verdicts{}).Checkpoint(); stops {
		t.Error("an unread state stopped a run")
	}
	keeps := map[string]bool{seams.OutcomeKeep: true, seams.OutcomeHold: true, seams.OutcomeAsToday: false}
	for outcome, want := range keeps {
		if got := control.New(all(outcome)).Keeps(); got != want {
			t.Errorf("%s keeps: %v", outcome, got)
		}
	}
	if control.Reason(seams.Verdict{Name: stopName, Who: operator}) != stoppedBy {
		t.Error("a reason with none given names the control and who")
	}
}

type acted struct {
	runs []string
	fail error
}

func (a *acted) Act(runID string, _ seams.Verdict) (bool, error) {
	a.runs = append(a.runs, runID)
	return a.fail == nil, a.fail
}

func noon() time.Time { return time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC) }

func parkedOver(t *testing.T, outcome string, statuses ...string) (control.Parked, *acted) {
	t.Helper()
	s := memory.New()
	for i, status := range statuses {
		run := store.Run{ID: "run_" + string(rune('a'+i)), Status: status, Created: noon()}
		if err := s.CreateRun(run); err != nil {
			t.Fatal(err)
		}
	}
	runs := &acted{}
	return control.Parked{Gate: control.New(all(outcome)), Store: s, Runs: runs, Now: noon}, runs
}

func TestFR20FR22FR24StopAndEmergencyStopReachEveryWaitingParkedAndQueuedRun(t *testing.T) {
	statuses := []string{store.RunWaiting, store.RunParked, store.RunQueued, store.RunCompleted, store.RunHeld}
	for outcome, want := range map[string]int{
		seams.OutcomeCancel: 3, seams.OutcomeHold: 3, seams.OutcomeAsToday: 2, seams.OutcomeWait: 0,
	} {
		parked, runs := parkedOver(t, outcome, statuses...)
		if err := parked.Enforce(); err != nil || len(runs.runs) != want {
			t.Errorf("%s reached %v (%v), want %d runs", outcome, runs.runs, err, want)
		}
		swept, again := parkedOver(t, outcome, statuses...)
		if err := swept.Sweep(); err != nil || (outcome == seams.OutcomeAsToday && len(again.runs) != 1) {
			t.Errorf("the sweep under %s reached %v (%v)", outcome, again.runs, err)
		}
	}
	unread := control.Parked{Gate: control.New(verdicts{}), Store: memory.New(), Runs: &acted{}, Now: noon}
	if unread.Enforce() == nil || unread.Sweep() == nil {
		t.Error("an unread state settled")
	}
}

func TestFR36AReleaseOrCancelReachesTheNamedHeldRunsOrEveryOne(t *testing.T) {
	parked, runs := parkedOver(t, seams.OutcomeAsToday, store.RunHeld, store.RunHeld, store.RunWaiting)
	if count, err := parked.Release(nil, operator); err != nil || count != 2 {
		t.Errorf("releasing every held run reached %d (%v)", count, err)
	}
	runs.fail = errBroken
	if count, err := parked.Cancel([]string{firstRun}, operator); !errors.Is(err, errBroken) || count != 0 {
		t.Errorf("cancelling one run that did not move counted %d (%v)", count, err)
	}
}

func TestFR21AListThatFailsIsTold(t *testing.T) {
	parked := control.Parked{Gate: control.New(all(seams.OutcomeCancel)), Store: broken{}, Runs: &acted{}, Now: noon}
	if err := parked.Enforce(); !errors.Is(err, errBroken) {
		t.Errorf("a broken list gave %v", err)
	}
}

type broken struct{}

func (broken) LapsedRuns(string, time.Time, int64, int) ([]string, int64, error) {
	return nil, 0, errBroken
}

func TestFR38EveryStatusTakesItsStepUnderEachControl(t *testing.T) {
	for _, c := range []struct{ status, outcome, want string }{
		{store.RunHeld, seams.OutcomeCancel, control.StepEnd},
		{store.RunQueued, seams.OutcomeHold, control.StepHold},
		{store.RunQueued, seams.OutcomeAsToday, control.StepStart},
		{store.RunHeld, seams.OutcomeAsToday, control.StepRelease},
		{store.RunWaiting, seams.OutcomeAsToday, control.StepGive},
		{store.RunCompleted, seams.OutcomeCancel, ""},
	} {
		if got := control.Step(c.status, seams.Verdict{Outcome: c.outcome}); got != c.want {
			t.Errorf("%s under %s: got %q, want %q", c.status, c.outcome, got, c.want)
		}
	}
	for held, want := range map[string]string{
		store.RunWaiting: store.RunWaiting, store.RunParked: store.RunParked, store.RunRunning: store.RunRunning,
		store.RunQueued: store.RunRunning,
	} {
		if got := control.Back(held); got != want {
			t.Errorf("a run held from %s goes back to %s", held, got)
		}
	}
	value := control.Event(seams.Verdict{Action: store.ControlStop, Who: operator, Reason: "why"}, noon())
	if value["reason"] != "why" || value["at"] != "2026-11-18T12:00:00Z" {
		t.Errorf("the event is %v", value)
	}
}

func TestFR20AStoppedRunsApprovalsAreClosedAndAHeldRunIsKnown(t *testing.T) {
	s := memory.New()
	if err := s.CreateRun(store.Run{ID: "run_1", Status: store.RunHeld}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{firstApproval, secondApproval} {
		err := s.CreateApproval(store.Approval{
			ID: id, RunID: map[string]string{firstApproval: "run_1", secondApproval: "run_2"}[id], Status: store.ApprovalPending,
			ExpiresAt: map[string]time.Time{secondApproval: noon().Add(time.Hour)}[id], RemindAt: noon(),
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	expectHeldApart(t, s)
	if err := control.Close(s, "run_1"); err != nil {
		t.Fatal(err)
	}
	if pending, _ := s.PendingApprovals(); len(pending) != 1 || pending[0].ID != secondApproval {
		t.Errorf("an approval with no deadline stayed pending: %+v", pending)
	}
	if err := control.Close(closedStore{s}, "run_1"); !errors.Is(err, errBroken) {
		t.Errorf("a broken list gave %v", err)
	}
}

func expectHeldApart(t *testing.T, s *memory.Store) {
	t.Helper()
	pending, _ := s.PendingApprovals()
	dues := control.Dues(s, pending, noon())
	if len(dues) != 1 || dues[0].ID != secondApproval || !dues[0].NudgeAt.Equal(noon()) {
		t.Errorf("the held run is not told apart: %+v", dues)
	}
}

type closedStore struct{ *memory.Store }

func (closedStore) PendingApprovals() ([]store.Approval, error) { return nil, errBroken }

// AC-24: one process at a time starts the queued runs; one that finds the claim taken leaves them, and a store with no
// queued run is not claimed.
// Proves AC-24.
func TestAC24OneProcessAtATimeStartsTheQueuedRuns(t *testing.T) {
	claims := 0
	taken := func(string, string) (func(), bool) {
		claims++
		return nil, false
	}
	parked, runs := parkedOver(t, seams.OutcomeAsToday, store.RunQueued, store.RunQueued)
	parked.Claim = taken
	if err := parked.Sweep(); err != nil || len(runs.runs) != 0 || claims != 1 {
		t.Errorf("with the claim taken the sweep reached %v (%v) after %d claims", runs.runs, err, claims)
	}
	idle, _ := parkedOver(t, seams.OutcomeAsToday, store.RunCompleted)
	idle.Claim = taken
	if err := idle.Sweep(); err != nil || claims != 1 {
		t.Errorf("a store with no queued run was claimed: %d (%v)", claims, err)
	}
	released := false
	free, reached := parkedOver(t, seams.OutcomeAsToday, store.RunQueued, store.RunQueued)
	free.Claim = func(string, string) (func(), bool) { return func() { released = true }, true }
	if err := free.Sweep(); err != nil || len(reached.runs) != 2 || reached.runs[0] != firstRun || !released {
		t.Errorf("with the claim free the sweep reached %v (%v), released %v", reached.runs, err, released)
	}
}

// kept moves the runs of a store as a control rules, one at a time, and says whether each moved, as the engine does.
type kept struct {
	store *memory.Store
	lock  sync.Mutex
}

func (k *kept) Act(runID string, verdict seams.Verdict) (bool, error) {
	k.lock.Lock()
	defer k.lock.Unlock()
	run, steps, err := k.store.LoadRun(runID)
	if err != nil {
		return false, err
	}
	held := &moving{record: run, saved: steps}
	moved := control.Acting{Store: k.store, Now: noon, Arm: func(slog.Attr, ...wakes.Wake) {}}.Move(held, verdict)
	if held.ended != "" {
		held.record.Status = store.RunStopped
	}
	return moved.Step != "", errors.Join(moved.Err, k.store.UpdateRun(held.record))
}

// late is a store whose list is read just before one of its runs is released by somebody else.
type late struct {
	*memory.Store
	t     *testing.T
	runID string
}

func (l late) LapsedRuns(status string, now time.Time, after int64, limit int) ([]string, int64, error) {
	page, last, err := l.Store.LapsedRuns(status, now, after, limit)
	run, _, loaded := l.LoadRun(l.runID)
	run.Status = store.RunWaiting
	if err := errors.Join(loaded, l.UpdateRun(run)); err != nil {
		l.t.Fatal(err)
	}
	return page, last, err
}

func heldRuns(t *testing.T, ids ...string) *memory.Store {
	t.Helper()
	s := memory.New()
	for _, id := range ids {
		run := store.Run{ID: id, Status: store.RunHeld, HeldFrom: store.RunWaiting, Created: noon()}
		if err := s.CreateRun(run); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

// AC-5: a run that is waiting again by the time its turn comes is left alone and not counted; the others are.
func TestAC5ARunThatIsNoLongerHeldAtItsTurnIsLeftAloneAndNotCounted(t *testing.T) {
	for name, act := range map[string]func(control.Parked) (int, error){
		"Release": func(p control.Parked) (int, error) { return p.Release(nil, operator) },
		"Cancel":  func(p control.Parked) (int, error) { return p.Cancel(nil, operator) },
	} {
		t.Run(name, func(t *testing.T) {
			s := heldRuns(t, firstRun, "run_b", "run_c")
			parked := control.Parked{Store: late{s, t, "run_b"}, Runs: &kept{store: s}, Now: noon}
			if count, err := act(parked); err != nil || count != 2 {
				t.Errorf("it counted %d (%v), want the two runs that were held", count, err)
			}
			if run, _, _ := s.LoadRun("run_b"); run.Status != store.RunWaiting {
				t.Errorf("the run that was waiting again is %s", run.Status)
			}
		})
	}
}

// AC-6: of two people who release the same held run at the same time, one record counts it.
func TestAC6TwoReleasesOfOneRunAddUpToOne(t *testing.T) {
	s := heldRuns(t, firstRun)
	parked := control.Parked{Store: s, Runs: &kept{store: s}, Now: noon}
	counts, both := make([]int, 2), sync.WaitGroup{}
	for i := range counts {
		both.Go(func() {
			count, err := parked.Release([]string{firstRun}, operator)
			if err != nil {
				t.Error(err)
			}
			counts[i] = count
		})
	}
	both.Wait()
	if counts[0]+counts[1] != 1 {
		t.Errorf("the two counts are %v, want one run in all", counts)
	}
}

// halfDone moves each run as it is told, and always with an error.
type halfDone map[string]bool

func (h halfDone) Act(runID string, _ seams.Verdict) (bool, error) {
	return h[runID], fmt.Errorf("%s: %w", runID, errBroken)
}

// AC-7: a run that was saved and then met an error counts, one that was not saved does not, and both errors are told.
func TestAC7AnErrorAfterTheSaveCountsAndOneOfTheSaveDoesNot(t *testing.T) {
	s := heldRuns(t, "run_saved", "run_unsaved")
	parked := control.Parked{Store: s, Runs: halfDone{"run_saved": true}, Now: noon}
	for name, ids := range map[string][]string{"every held run": nil, "named runs": {"run_saved", "run_unsaved"}} {
		count, err := parked.Cancel(ids, operator)
		if count != 1 || err == nil || !strings.Contains(err.Error(), "run_saved") ||
			!strings.Contains(err.Error(), "run_unsaved") {
			t.Errorf("%s counted %d (%v), want 1 and both errors", name, count, err)
		}
	}
}
