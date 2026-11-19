package checkback_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/checkback"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/tickets"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

func TestSoonerGivesTheEarlierOfTheDeadlineAndTheReminder(t *testing.T) {
	deadline, check := now().Add(time.Hour), now().Add(time.Minute)
	if !checkback.Sooner(time.Time{}, check).Equal(check) || !checkback.Sooner(deadline, check).Equal(check) ||
		!checkback.Sooner(deadline, time.Time{}).Equal(deadline) || !checkback.Sooner(check, deadline).Equal(check) {
		t.Fatal("sooner did not give the earlier time")
	}
}

func TestAnEndedRunClearsEveryReminderAndKeepsTheRestOfTheMarker(t *testing.T) {
	marked := checkback.Mark(parked("ticket:verify#1"), shopOwner(), 5*time.Minute, now())
	cleared := checkback.Cleared([]store.StepResult{marked, parked("ticket:other#1")})
	if len(cleared) != 1 {
		t.Fatalf("cleared %+v", cleared)
	}
	if _, ok := checkback.At(cleared[0]); ok || cleared[0].Output.(map[string]any)["runId"] != runOne {
		t.Fatalf("the cleared step is %+v", cleared[0])
	}
}

func TestAWakeOfAStepWithNoAttemptInItsEventCarriesTheStepsAttempt(t *testing.T) {
	marked := checkback.Mark(parked("model:verify"), shopOwner(), 5*time.Minute, now())
	if found := checkback.Wakes(runOne, []store.StepResult{marked}, 0); len(found) != 1 || found[0].Step == nil ||
		found[0].Step.Attempt != 1 {
		t.Fatalf("the wakes: %+v", found)
	}
}

func TestAStepItsOwnCheckOwnsAnswersThroughTheCallbackPath(t *testing.T) {
	res := checkback.Mark(parked("model:verify"), shopOwner(), 5*time.Minute, now())
	seen := wire.CheckRequest{}
	var called string
	c := checkback.Checking{
		Own: func(store.StepResult) checkback.Checker {
			return checker{got: wire.CheckResponse{Ready: true}, seen: &seen}
		},
		Answer:   func(tickets.Ref, any) (bool, error) { called = "ticket"; return true, nil },
		Callback: func(tickets.Ref, any) (bool, error) { called = "callback"; return true, nil },
		Now:      now,
	}
	if _, err := c.Fire(context.Background(), checkback.Reminder{Result: res, Every: time.Minute}); err != nil ||
		called != "callback" {
		t.Fatalf("fired %v through %q", err, called)
	}
	c.Own = func(store.StepResult) checkback.Checker { return nil }
	if _, err := c.Fire(context.Background(), checkback.Reminder{Result: res}); !errors.Is(err, checkback.ErrNoCheck) {
		t.Fatalf("a step no check owns gave %v", err)
	}
}

func TestAWorkerGenerationReadBackAsANumberKeepsItsWorker(t *testing.T) {
	for _, worker := range []any{float64(3), "3"} {
		res := checkback.Mark(parked("ticket:verify#1"), shopOwner(), 5*time.Minute, now())
		res.Output.(map[string]any)["worker"] = worker
		steps := &oneStep{held: res}
		keyed, _ := keyedOver(steps, wire.CheckResponse{}, nil)
		var asked int
		keyed.WorkerAt = func(generation int) (checkback.Checker, bool) {
			asked = generation
			return nil, false
		}
		_ = keyed.Remind(context.Background(), wakes.StepKey{Run: runOne, Path: verifyPath, Attempt: 1})
		if want := map[bool]int{true: 3, false: 0}[worker == float64(3)]; asked != want {
			t.Errorf("a worker kept as %v was read as %d", worker, asked)
		}
	}
}

func TestAKeyedReminderAnswersAnOwnedFindingThroughTheCallback(t *testing.T) {
	steps := &oneStep{held: checkback.Mark(parked("model:verify"), shopOwner(), 5*time.Minute, now())}
	keyed, _ := keyedOver(steps, wire.CheckResponse{}, nil)
	seen := wire.CheckRequest{}
	keyed.Own = func(store.StepResult) checkback.Checker {
		return checker{got: wire.CheckResponse{Ready: true, Output: "done"}, seen: &seen}
	}
	var given any
	keyed.Callback = func(_ tickets.Ref, payload any) (bool, error) { given = payload; return true, nil }
	if err := keyed.Remind(context.Background(), wakes.StepKey{Run: runOne, Path: verifyPath, Attempt: 1}); err != nil ||
		given != "done" {
		t.Fatalf("reminded %v, gave %v", err, given)
	}
}

type remindersRun struct {
	spawned []func(context.Context)
	failed  []error
	armed   []wakes.Wake
}

func (r *remindersRun) reminders(worker checkback.Checker) checkback.Reminders {
	return checkback.Reminders{
		WorkerAt: checkback.Within(func(int) checkback.Checker { return worker }),
		Ticket:   func(tickets.Ref, any) (bool, error) { return false, errDown },
		Now:      now,
		Spawn:    func(do func(context.Context)) { r.spawned = append(r.spawned, do) },
		Failed: func(_, _ string, err error) {
			if err != nil {
				r.failed = append(r.failed, err)
			}
		},
		Arm:     func(_ string, found ...checkback.Wake) { r.armed = append(r.armed, found...) },
		Tickets: minter{},
		Lock:    func(string) func() { return func() {} },
		Lag:     time.Second,
	}
}

type minter struct{}

func (minter) Mint(ref tickets.Ref) string { return "https://door.example/tickets/" + ref.Path }

func TestDueRemindersAnswerOnceTheLockIsFreeAndArmTheNextAllTheSame(t *testing.T) {
	r := &remindersRun{}
	seen := wire.CheckRequest{}
	m := r.reminders(checker{got: wire.CheckResponse{Ready: true, Output: "ok"}, seen: &seen})
	marked := checkback.Mark(parked("ticket:verify#1"), shopOwner(), 5*time.Minute, now())
	saved := map[string]store.StepResult{}
	run := store.Run{ID: runOne, Agent: "shop"}
	m.FireDue(run, []store.StepResult{marked}, now().Add(time.Hour),
		func(path string, res store.StepResult) { saved[path] = res })
	if len(saved) != 1 || len(r.spawned) != 1 || seen.Ticket.URL == "" {
		t.Fatalf("saved %+v, spawned %d, ticket %+v", saved, len(r.spawned), seen.Ticket)
	}
	r.spawned[0](context.Background())
	if len(r.failed) != 1 || !errors.Is(r.failed[0], errDown) {
		t.Fatalf("the late answer failed with %v", r.failed)
	}
	none := &remindersRun{}
	none.reminders(nil).FireDue(run, []store.StepResult{marked}, now().Add(time.Hour),
		func(string, store.StepResult) { t.Fatal("a step with no check was saved") })
}

func TestARemindWakeReadsItsOneStepThroughTheReminders(t *testing.T) {
	r := &remindersRun{}
	seen := wire.CheckRequest{}
	m := r.reminders(checker{got: wire.CheckResponse{}, seen: &seen})
	m.Now = func() time.Time { return now().Add(6 * time.Minute) }
	m.Steps = &oneStep{held: checkback.Mark(parked("ticket:verify#1"), shopOwner(), 5*time.Minute, now())}
	if err := m.Remind(context.Background(), wakes.StepKey{Run: runOne, Path: verifyPath, Attempt: 1}); err != nil ||
		len(r.armed) != 1 {
		t.Fatalf("reminded %v, armed %+v", err, r.armed)
	}
}
