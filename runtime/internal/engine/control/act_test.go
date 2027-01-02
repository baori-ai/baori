package control_test

import (
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/control"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/engine/slowtool"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

const (
	heldRun   = "run_h"
	checkPath = "check"
)

type moving struct {
	record  store.Run
	saved   []store.StepResult
	applied []map[string]any
	ended   string
	thawed  control.Thawed
}

func (m *moving) Record() *store.Run           { return &m.record }
func (m *moving) Saved() []store.StepResult    { return m.saved }
func (m *moving) Applied(value map[string]any) { m.applied = append(m.applied, value) }
func (m *moving) End(reason string)            { m.ended = reason }
func (m *moving) SetStatus(status string)      { m.record.Status = status }
func (m *moving) Thawed(thawed control.Thawed) { m.thawed = thawed }
func verdictOf(outcome string) seams.Verdict {
	return seams.Verdict{Outcome: outcome, Name: stopName, Who: operator}
}

func acting(s control.Closer, armed *[]wakes.Wake) control.Acting {
	return control.Acting{Store: s, Now: noon, Arm: func(_ slog.Attr, found ...wakes.Wake) {
		*armed = append(*armed, found...)
	}}
}

// AC-7 AC-12: at its checkpoint a running run is stopped with the reason under Stop and held under Emergency stop.
func TestAC7AC12TheCheckpointStopsWithAReasonOrHolds(t *testing.T) {
	var armed []wakes.Wake
	a := acting(memory.New(), &armed)
	held := &moving{record: store.Run{ID: heldRun, Status: store.RunRunning}}
	if !a.Checkpoint(held, verdictOf(seams.OutcomeHold)) || held.record.HeldFrom != store.RunRunning ||
		!held.record.HeldAt.Equal(noon()) || len(held.applied) != 1 {
		t.Errorf("a held run is %+v", held.record)
	}
	stopped := &moving{record: store.Run{ID: heldRun, Status: store.RunRunning}}
	if a.Checkpoint(stopped, verdictOf(seams.OutcomeStop)) || stopped.record.Reason != stoppedBy {
		t.Errorf("a stopped run is %+v", stopped.record)
	}
}

// AC-8 AC-13: Stop ends a parked run and closes its approvals; Emergency stop holds it.
func TestAC8AC13AParkedRunIsEndedOrHeld(t *testing.T) {
	s := memory.New()
	_ = s.CreateApproval(store.Approval{ID: firstApproval, RunID: heldRun, Status: store.ApprovalPending})
	var armed []wakes.Wake
	a := acting(s, &armed)
	ended := &moving{record: store.Run{ID: heldRun, Status: store.RunParked}}
	moved := a.Move(ended, verdictOf(seams.OutcomeCancel))
	if moved.Step != control.StepEnd || moved.Err != nil || ended.ended != stoppedBy {
		t.Errorf("an ended run moved %+v, ended %q", moved, ended.ended)
	}
	if pending, _ := s.PendingApprovals(); len(pending) != 0 {
		t.Errorf("the ended run's approval stayed pending: %+v", pending)
	}
	held := &moving{record: store.Run{ID: heldRun, Status: store.RunWaiting}}
	if moved := a.Move(held, verdictOf(seams.OutcomeHold)); moved.Status != store.RunHeld ||
		held.record.HeldFrom != store.RunWaiting {
		t.Errorf("a held run moved %+v from %q", moved, held.record.HeldFrom)
	}
	done := &moving{record: store.Run{ID: heldRun, Status: store.RunCompleted}}
	if moved := a.Move(done, verdictOf(seams.OutcomeCancel)); moved.Step != "" || len(done.applied) != 0 {
		t.Errorf("a completed run moved %+v", moved)
	}
}

// AC-30: a released run waits again with its approval and ticket deadlines moved on by the hour it was held, and
// their wakes armed again.
func TestAC30AReleasedRunsDeadlinesContinueFromTheTimeTheyHadLeft(t *testing.T) {
	s := memory.New()
	_ = s.CreateRun(store.Run{ID: heldRun, Status: store.RunHeld})
	expires := noon().Add(time.Hour)
	_ = s.CreateApproval(store.Approval{
		ID: firstApproval, RunID: heldRun, Status: store.ApprovalPending, ExpiresAt: expires,
	})
	_ = s.CreateApproval(store.Approval{ID: secondApproval, RunID: "run_other", Status: store.ApprovalPending})
	ticket := store.StepResult{
		Path: checkPath, Status: events.StatusWaiting, Attempt: 1, Awaiting: slowtool.Event(checkPath, 1),
		Output: slowtool.Marker(heldRun, checkPath, expires),
	}
	var armed []wakes.Wake
	run := &moving{
		record: store.Run{ID: heldRun, Status: store.RunHeld, HeldFrom: store.RunWaiting, HeldAt: noon().Add(-time.Hour)},
		saved:  []store.StepResult{ticket, {Path: "done", Status: events.StatusDone}},
	}
	moved := acting(s, &armed).Move(run, seams.Verdict{Outcome: seams.OutcomeAsToday})
	if moved.Step != control.StepRelease || moved.Err != nil || run.record.Status != store.RunWaiting ||
		!run.record.HeldAt.IsZero() || run.record.HeldFrom != "" {
		t.Fatalf("the released run moved %+v to %+v", moved, run.record)
	}
	later := expires.Add(time.Hour)
	if len(run.thawed.Approvals) != 1 || !run.thawed.Approvals[0].ExpiresAt.Equal(later) ||
		!run.thawed.Deadline.Equal(later) {
		t.Errorf("the thawed run is %+v", run.thawed)
	}
	if len(armed) == 0 {
		t.Error("no wake was armed again for the released run")
	}
}

// AC-30: a release with nothing held moves nothing, and a store that cannot list the approvals is told.
func TestAC30AThawOfNoTimeMovesNothingAndABrokenListIsTold(t *testing.T) {
	run := store.Run{ID: heldRun, Deadline: noon()}
	if thawed, err := control.Thaw(memory.New(), run, nil, 0); err != nil || !thawed.Deadline.Equal(noon()) {
		t.Errorf("a thaw of no time gave %+v (%v)", thawed, err)
	}
	if _, err := control.Thaw(closedStore{memory.New()}, run, nil, time.Hour); !errors.Is(err, errBroken) {
		t.Errorf("a broken list gave %v", err)
	}
	for name, at := range map[string]time.Time{"never held": {}, "held later": noon().Add(time.Hour)} {
		if got := control.HeldFor(store.Run{HeldAt: at}, noon()); got != 0 {
			t.Errorf("a run %s was held for %v", name, got)
		}
	}
}

// AC-5 AC-30: a run a control woke or released goes on once its lock is let go, and a waiting one gets its kept
// answers.
func TestAC5AC30AMovedRunGoesOnOrIsGivenItsKeptAnswers(t *testing.T) {
	for _, c := range []struct {
		moved              control.Moved
		resumed, delivered bool
	}{
		{control.Moved{Step: control.StepStart, Status: store.RunRunning}, true, false},
		{control.Moved{Step: control.StepGive, Answered: true}, true, false},
		{control.Moved{Step: control.StepRelease, Status: store.RunWaiting}, false, true},
		{control.Moved{Step: control.StepGive}, false, true},
		{control.Moved{Step: control.StepEnd}, false, false},
	} {
		resumed, delivered := false, false
		err := c.moved.GoOn(func(string) { resumed = true }, func(string) error {
			delivered = true
			return nil
		})
		if err != nil || resumed != c.resumed || delivered != c.delivered {
			t.Errorf("%+v resumed %v delivered %v (%v)", c.moved, resumed, delivered, err)
		}
	}
}

// AC-5 AC-10 AC-15: an answer is kept under Pause and Emergency stop and refused under Stop with its sentence.
func TestAC5AC10AC15AnAnswerIsKeptOrRefusedByTheTicketsColumn(t *testing.T) {
	refused := control.New(all(seams.OutcomeRefuse)).Answer()
	var told *control.RefusedError
	if !errors.As(refused, &told) || told.Error() != "refused" {
		t.Errorf("an answer under Stop gave %v", refused)
	}
	if err := control.New(all(seams.OutcomeKeep)).Answer(); err != nil {
		t.Errorf("an answer under Pause gave %v", err)
	}
	if err := control.New(verdicts{}).Answer(); err == nil {
		t.Error("an answer under an unread state was taken")
	}
	verdict, err := control.Parked{Gate: control.New(all(seams.OutcomeKeep))}.TicketVerdict()
	if err != nil || verdict.Outcome != seams.OutcomeKeep {
		t.Errorf("the ticket verdict is %+v (%v)", verdict, err)
	}
	answered := []store.StepResult{{Answered: &store.Approval{Status: store.ApprovalApproved}}}
	if !control.Answered(answered) || control.Answered(nil) {
		t.Error("an answered approval is not told apart")
	}
	given := seams.Verdict{Name: stopName, Who: operator, Reason: "deploy"}
	if got := control.Reason(given); got != stoppedBy+": deploy" {
		t.Errorf("the reason is %q", got)
	}
}

// AC-29: a control over more runs than one page reaches every one, a page at a time.
func TestAC29AControlOverManyRunsReachesEveryPage(t *testing.T) {
	statuses := make([]string, control.Batch+1)
	for i := range statuses {
		statuses[i] = store.RunWaiting
	}
	parked, runs := parkedOver(t, seams.OutcomeCancel, statuses...)
	if err := parked.Enforce(); err != nil || len(runs.runs) != control.Batch+1 {
		t.Errorf("the control reached %d runs (%v)", len(runs.runs), err)
	}
}

// unreadRuns is a store that cannot read a run.
type unreadRuns struct{ *memory.Store }

func (unreadRuns) LoadRun(string) (store.Run, []store.StepResult, error) {
	return store.Run{}, nil, errBroken
}

// AC-13: an approval of a run that cannot be read does not expire: the run may be held, and its deadlines wait then.
func TestAC13TheSweepLeavesAnApprovalOfAnUnreadRunAlone(t *testing.T) {
	pending := []store.Approval{{ID: firstApproval, RunID: heldRun}}
	if dues := control.Dues(unreadRuns{memory.New()}, pending, noon()); len(dues) != 0 {
		t.Errorf("the dues are %+v", dues)
	}
}

// AC-13: the expiry sweep reminds of an approval of a run that is gone as today, and of none of a run that ended.
func TestAC13TheSweepActsOnAGoneRunAsTodayAndRemindsOfNoEndedRun(t *testing.T) {
	s := memory.New()
	_ = s.CreateRun(store.Run{ID: heldRun, Status: store.RunStopped})
	pending := []store.Approval{{ID: firstApproval, RunID: heldRun}, {ID: secondApproval, RunID: "run_gone"}}
	dues := control.Dues(s, pending, noon())
	if len(dues) != 2 || !dues[0].NudgeAt.IsZero() || !dues[1].NudgeAt.Equal(noon()) {
		t.Errorf("the dues are %+v", dues)
	}
}

// AC-1902: a run held at its checkpoint or while it waits carries the reason, and a release clears it.
func TestAC1902AHeldRunCarriesItsReasonAndAReleaseClearsIt(t *testing.T) {
	var armed []wakes.Wake
	a := acting(memory.New(), &armed)
	checkpoint := &moving{record: store.Run{ID: heldRun, Status: store.RunRunning}}
	if !a.Checkpoint(checkpoint, verdictOf(seams.OutcomeHold)) || checkpoint.record.Reason != stoppedBy {
		t.Errorf("a run held at its checkpoint reads %q", checkpoint.record.Reason)
	}
	waiting := &moving{record: store.Run{ID: heldRun, Status: store.RunWaiting}}
	if moved := a.Move(waiting, verdictOf(seams.OutcomeHold)); moved.Status != store.RunHeld ||
		waiting.record.Reason != stoppedBy {
		t.Errorf("a run held while waiting reads %q", waiting.record.Reason)
	}
	moved := a.Move(waiting, seams.Verdict{Outcome: seams.OutcomeAsToday})
	if moved.Step != control.StepRelease || waiting.record.Reason != "" {
		t.Errorf("a released run moved %+v and still reads %q", moved, waiting.record.Reason)
	}
}

// AC-8: the rule for held runs only is asked for by name. Without it, Stop, Emergency stop and a cancel of a pinned
// release move runs that were never held, as before.
func TestAC8OnlyAVerdictForHeldRunsLeavesTheOthersAlone(t *testing.T) {
	never := map[string]string{
		store.RunQueued: control.StepEnd, store.RunWaiting: control.StepEnd, store.RunParked: control.StepEnd,
	}
	for status, want := range never {
		verdict := seams.Verdict{Outcome: seams.OutcomeCancel, Action: store.ControlCancel}
		if got := control.Step(status, verdict); got != want {
			t.Errorf("a cancel moves a %s run with %q, want %q", status, got, want)
		}
		if got := control.Step(status, verdictOf(seams.OutcomeHold)); got != control.StepHold {
			t.Errorf("an emergency stop moves a %s run with %q", status, got)
		}
		for _, outcome := range []string{seams.OutcomeCancel, seams.OutcomeHold, seams.OutcomeAsToday} {
			if got := control.Step(status, seams.Verdict{Outcome: outcome, HeldOnly: true}); got != "" {
				t.Errorf("held runs only, %s: a %s run took the step %q", outcome, status, got)
			}
		}
	}
	for outcome, want := range map[string]string{
		seams.OutcomeCancel: control.StepEnd, seams.OutcomeAsToday: control.StepRelease,
	} {
		if got := control.Step(store.RunHeld, seams.Verdict{Outcome: outcome, HeldOnly: true}); got != want {
			t.Errorf("held runs only, %s: a held run took the step %q, want %q", outcome, got, want)
		}
	}
}
