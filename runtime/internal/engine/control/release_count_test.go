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
