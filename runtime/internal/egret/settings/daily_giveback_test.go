package settings

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/plan"
)

// @obligation AC-13
// AC-13: a run counted and then not started is given back: after the most runs a further run is refused, a run given
// back on another guard sharing the folder lets one more start, and an agent with nothing counted that day is left
// as it is.
func TestAC13ARunGivenBackLetsOneMoreStartAcrossGuards(t *testing.T) {
	dir := t.TempDir()
	day := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	one, two := guardOver(t, dir, day), guardOver(t, dir, day)
	fillDay(t, one)
	if err := one.AdmitPlan(&plan.Plan{Agent: agentRefund}); !errors.Is(err, ErrRunsPerDay) {
		t.Fatalf("a run past the most gave %v", err)
	}
	if err := two.GiveBack(agentRefund, day); err != nil {
		t.Fatal(err)
	}
	if err := one.AdmitPlan(&plan.Plan{Agent: agentRefund}); err != nil {
		t.Fatalf("a run after one was given back gave %v", err)
	}
	for _, err := range []error{two.GiveBack("billing", day), two.GiveBack(agentRefund, day.AddDate(0, 0, -1))} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if count, err := two.Count(agentRefund, day); err != nil || count != dailyLimit {
		t.Fatalf("the kept count is %d (%v), want %d", count, err, dailyLimit)
	}
	if count, _ := two.Count("billing", day); count != 0 {
		t.Fatalf("an agent with nothing counted has %d", count)
	}
}

// @obligation AC-91
// AC-91: runs given back on one guard while another counts new runs over the same folder (a barrier, go test -race)
// are never lost: the kept count is the most, less what was given back, plus what was admitted after.
func TestAC91GivingBackWhileAnotherGuardCountsLosesNoCount(t *testing.T) {
	const backs, tries = 3, 12
	dir := t.TempDir()
	day := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	one, two := guardOver(t, dir, day), guardOver(t, dir, day)
	fillDay(t, one)
	admitted := raceGiveBacks(t, two, one, day, backs, tries)
	count, err := one.Count(agentRefund, day)
	if err != nil || admitted > backs || count != dailyLimit-backs+admitted {
		t.Fatalf("admitted %d, kept %d (%v); want at most %d admitted and nothing lost", admitted, count, err,
			backs)
	}
}

// fillDay starts dailyLimit runs of the agent on daily, so the day is full.
func fillDay(t *testing.T, daily *Daily) {
	t.Helper()
	for range dailyLimit {
		if err := daily.AdmitPlan(&plan.Plan{Agent: agentRefund}); err != nil {
			t.Fatal(err)
		}
	}
}

// raceGiveBacks gives back backs runs on giver while counter tries new runs, all at once behind one barrier, and gives
// how many runs counter admitted; any error but runs-per-day-reached fails the test.
func raceGiveBacks(t *testing.T, giver, counter *Daily, day time.Time, backs, tries int) int64 {
	t.Helper()
	start := make(chan struct{})
	var admitted atomic.Int64
	var wg sync.WaitGroup
	for range backs {
		wg.Go(func() {
			<-start
			if err := giver.GiveBack(agentRefund, day); err != nil {
				t.Errorf("giving back: %v", err)
			}
		})
	}
	for range tries {
		wg.Go(func() {
			<-start
			err := counter.AdmitPlan(&plan.Plan{Agent: agentRefund})
			switch {
			case err == nil:
				admitted.Add(1)
			case !errors.Is(err, ErrRunsPerDay):
				t.Errorf("got %v, want admitted or runs-per-day-reached", err)
			}
		})
	}
	close(start)
	wg.Wait()
	return admitted.Load()
}
