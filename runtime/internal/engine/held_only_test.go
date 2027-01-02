package engine_test

import (
	"errors"
	"reflect"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/controls"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// stood is a run as an operator finds it: its record, its steps, its events and its open approvals.
type stood struct {
	Run       store.Run
	Steps     []store.StepResult
	Events    any
	Approvals []store.Approval
}

func asItStands(b *bench, runID string) stood {
	b.t.Helper()
	run, steps, err := b.store.LoadRun(runID)
	pending, listed := b.store.PendingApprovals()
	if err = errors.Join(err, listed); err != nil {
		b.t.Fatal(err)
	}
	return stood{Run: run, Steps: steps, Events: b.events(runID), Approvals: pending}
}

// neverHeld gives a waiting, a parked and a queued run with Pause on, none of which was ever held.
func neverHeld(b *bench, e *engine.Engine, s *controls.Service) []string {
	b.t.Helper()
	begin := func(step string) string {
		runID, err := e.Start(engine.StartRequest{Plan: planOf(b.t, step)})
		if err != nil {
			b.t.Fatal(err)
		}
		e.Wait()
		return runID
	}
	waiting, parked := begin(askLead), begin(askLead)
	run, _, err := b.store.LoadRun(parked)
	if err != nil {
		b.t.Fatal(err)
	}
	run.Status = store.RunParked
	if err = b.store.UpdateRun(run); err != nil {
		b.t.Fatal(err)
	}
	applied(b, s, store.ControlPause)
	queued := begin(firstTool)
	expect(b.t, "the queued run", b.status(queued), store.RunQueued)
	expect(b.t, "the waiting run", b.status(waiting), store.RunWaiting)
	return []string{waiting, parked, queued}
}

func lastRecord(b *bench) store.ControlRecord {
	b.t.Helper()
	records, err := b.store.(store.Controls).ControlRecords(1)
	if err != nil || len(records) != 1 {
		b.t.Fatalf("the last control record is %+v (%v)", records, err)
	}
	return records[0]
}

// AC-4: a named run that was never held is left as it stands by Release and by Cancel, and the record says 0.
func TestAC4AReleaseAndACancelLeaveANamedRunThatWasNeverHeldAlone(t *testing.T) {
	for _, action := range []string{store.ControlRelease, store.ControlCancel} {
		t.Run(action, func(t *testing.T) {
			inBubble(t, func(b *bench) { leavesAlone(b, action) })
		})
	}
}

func leavesAlone(b *bench, action string) {
	b.t.Helper()
	e, s := controlled(b)
	runs, before := neverHeld(b, e, s), []stood{}
	for _, id := range runs {
		before = append(before, asItStands(b, id))
	}
	if _, err := s.Apply(controls.Request{Action: action, Who: operatorName, Revision: -1, Runs: runs}); err != nil {
		b.t.Fatal(err)
	}
	e.Wait()
	for i, id := range runs {
		if now := asItStands(b, id); !reflect.DeepEqual(now, before[i]) {
			b.t.Errorf("%s moved a run that was not held:\n%+v\nwas\n%+v", action, now, before[i])
		}
	}
	if got := lastRecord(b); got.Runs != 0 || got.Action != action || got.Who != operatorName {
		b.t.Errorf("the record is %+v, want 0 runs", got)
	}
}

// AC-6: two people who release the same held run at once wake it once, and their two counts add up to 1.
func TestAC6TwoReleasesOfOneHeldRunAtOnceCountItOnce(t *testing.T) {
	inBubble(t, func(b *bench) {
		e, s := controlled(b)
		runID, err := e.Start(engine.StartRequest{Plan: planOf(b.t, askLead)})
		if err != nil {
			t.Fatal(err)
		}
		e.Wait()
		applied(b, s, store.ControlEmergencyStop)
		applied(b, s, store.ControlUndoEmergencyStop)
		counts, both := make([]int, 2), sync.WaitGroup{}
		for i := range counts {
			both.Go(func() {
				count, err := e.Effects().Release([]string{runID}, operatorName)
				if err != nil {
					t.Error(err)
				}
				counts[i] = count
			})
		}
		both.Wait()
		e.Wait()
		expect(t, "both counts together", counts[0]+counts[1], 1)
		expect(t, "the status after both", b.status(runID), store.RunWaiting)
	})
}

// closeless is a store whose approvals cannot be closed.
type closeless struct{ *brokenStore }

func (closeless) CloseApproval(string) (store.Approval, bool, error) {
	return store.Approval{}, false, errBroken
}

// AC-7: a run whose new status was saved counts although another write failed, and one whose status was not saved does
// not. The person is told of the failure each time.
func TestAC7ACountFollowsTheSavedStatusAndEveryFailureIsTold(t *testing.T) {
	for _, c := range []struct {
		name string
		over func(*brokenStore) store.Store
		want int
	}{
		{"its approval does not close", func(s *brokenStore) store.Store { return closeless{s} }, 1},
		{"its event is lost", func(s *brokenStore) store.Store { s.append = errBroken; return s }, 1},
		{"its status is not saved", func(s *brokenStore) store.Store { s.update = errBroken; return s }, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				runID := b.runToRest(planOf(b.t, askLead), nil)
				run, _, _ := b.store.LoadRun(runID)
				run.Status, run.HeldFrom = store.RunHeld, store.RunWaiting
				if err := b.store.UpdateRun(run); err != nil {
					t.Fatal(err)
				}
				e := b.engineOver(c.over(&brokenStore{Store: b.store}))
				defer e.Close()
				count, err := e.Effects().Cancel([]string{runID}, operatorName)
				if count != c.want || !errors.Is(err, errBroken) {
					t.Errorf("the cancel counted %d (%v), want %d and the error", count, err, c.want)
				}
			})
		})
	}
}
