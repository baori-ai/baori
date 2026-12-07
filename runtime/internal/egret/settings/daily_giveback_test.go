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
// AC-13: a run counted and then not started is given back by its token: after the most runs a further run is refused,
// the token given back on another guard sharing the folder lets one more start, and the zero token or a token of an
// agent with nothing counted leaves every count as it is.
func TestAC13ARunGivenBackLetsOneMoreStartAcrossGuards(t *testing.T) {
	dir := t.TempDir()
	day := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	one, two := guardOver(t, dir, day), guardOver(t, dir, day)
	spent := fillDay(t, one)
	refuseNext(t, one)
	giveBack(t, two, spent[0], DailyToken{}, DailyToken{Agent: agentOther, Day: spent[0].Day})
	if _, err := one.AdmitPlan(&plan.Plan{Agent: agentRefund}); err != nil {
		t.Fatalf("a run after one was given back gave %v", err)
	}
	countIs(t, two, agentRefund, day, dailyLimit)
	countIs(t, two, agentOther, day, 0)
}

// @obligation AC-13
// AC-13: a count spent just before midnight UTC and given back just after it goes back to the day it was spent on,
// never to the new day: the new day's count, spent by another run, is left as it is, and a count is never taken below
// zero.
func TestAC13AGiveBackAcrossMidnightLeavesTheNewDayAsItIs(t *testing.T) {
	before := time.Date(2026, 12, 7, 23, 59, 59, 0, time.UTC)
	var now atomic.Pointer[time.Time]
	now.Store(&before)
	daily := guardOver(t, t.TempDir(), before)
	daily.Now = func() time.Time { return *now.Load() }
	late, err := daily.AdmitPlan(&plan.Plan{Agent: agentRefund})
	if err != nil || late.Day != "2026-12-07" {
		t.Fatalf("a run before midnight gave %+v (%v)", late, err)
	}
	after := before.Add(2 * time.Second)
	now.Store(&after)
	early, err := daily.AdmitPlan(&plan.Plan{Agent: agentRefund})
	if err != nil || early.Day != "2026-12-08" {
		t.Fatalf("a run after midnight gave %+v (%v)", early, err)
	}
	giveBack(t, daily, late, late)
	countIs(t, daily, agentRefund, after, 1)
	giveBack(t, daily, early, early)
	countIs(t, daily, agentRefund, after, 0)
}

// @obligation AC-91
// AC-91: runs given back on one guard while another counts new runs over the same folder (a barrier, go test -race)
// are never lost: the kept count is the most, less what was given back, plus what was admitted after.
func TestAC91GivingBackWhileAnotherGuardCountsLosesNoCount(t *testing.T) {
	const backs, tries = 3, 12
	dir := t.TempDir()
	day := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	one, two := guardOver(t, dir, day), guardOver(t, dir, day)
	spent := fillDay(t, one)
	admitted := raceGiveBacks(t, two, one, spent[:backs], tries)
	count, err := one.Count(agentRefund, day)
	if err != nil || admitted > backs || count != dailyLimit-backs+admitted {
		t.Fatalf("admitted %d, kept %d (%v); want at most %d admitted and nothing lost", admitted, count, err,
			backs)
	}
}

// fillDay starts dailyLimit runs of the agent on daily, so the day is full, and gives the token of each.
func fillDay(t *testing.T, daily *Daily) []DailyToken {
	t.Helper()
	spent := make([]DailyToken, 0, dailyLimit)
	for range dailyLimit {
		token, err := daily.AdmitPlan(&plan.Plan{Agent: agentRefund})
		if err != nil {
			t.Fatal(err)
		}
		spent = append(spent, token)
	}
	return spent
}

// refuseNext fails the test unless the next run of the agent on daily is refused with runs-per-day-reached.
func refuseNext(t *testing.T, daily *Daily) {
	t.Helper()
	if token, err := daily.AdmitPlan(&plan.Plan{Agent: agentRefund}); !errors.Is(err, ErrRunsPerDay) ||
		token != (DailyToken{}) {
		t.Fatalf("a run past the most gave %+v (%v)", token, err)
	}
}

// giveBack gives back each token on daily and fails the test on an error.
func giveBack(t *testing.T, daily *Daily, tokens ...DailyToken) {
	t.Helper()
	for _, token := range tokens {
		if err := daily.GiveBack(token); err != nil {
			t.Fatalf("giving back %+v: %v", token, err)
		}
	}
}

// countIs fails the test unless daily counted want runs of the agent on the UTC day of at.
func countIs(t *testing.T, daily *Daily, agent string, at time.Time, want int64) {
	t.Helper()
	if count, err := daily.Count(agent, at); err != nil || count != want {
		t.Fatalf("the kept count of %s is %d (%v), want %d", agent, count, err, want)
	}
}

// raceGiveBacks gives back each token on giver while counter tries new runs, all at once behind one barrier, and gives
// how many runs counter admitted; any error but runs-per-day-reached fails the test.
func raceGiveBacks(t *testing.T, giver, counter *Daily, tokens []DailyToken, tries int) int64 {
	t.Helper()
	start := make(chan struct{})
	var admitted atomic.Int64
	var wg sync.WaitGroup
	for _, token := range tokens {
		wg.Go(func() {
			<-start
			if err := giver.GiveBack(token); err != nil {
				t.Errorf("giving back: %v", err)
			}
		})
	}
	for range tries {
		wg.Go(func() {
			<-start
			_, err := counter.AdmitPlan(&plan.Plan{Agent: agentRefund})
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
