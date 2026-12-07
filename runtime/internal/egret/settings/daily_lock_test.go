package settings

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/plan"
)

// dailyLimit is the runs.max_per_day the racing guards apply.
const dailyLimit = 7

// guardOver is one guard's Daily over the shared dir, with its own applied store holding dailyLimit.
func guardOver(t *testing.T, dir string, day time.Time) *Daily {
	t.Helper()
	applied := &Store{}
	limited := version(t, 1, map[string]any{fieldKey: KeyRunsPerDay, fieldType: typeInteger, fieldValue: dailyLimit})
	if err := applied.Put(limited); err != nil {
		t.Fatal(err)
	}
	return &Daily{Environment: limited.Environment, Applied: applied, Dir: dir, Now: func() time.Time { return day }}
}

// raceAdmissions starts perGuard new runs on each guard at once, behind one barrier, and gives how many were admitted
// and how many refused with runs-per-day-reached; any other error fails the test.
func raceAdmissions(t *testing.T, guards []*Daily, perGuard int) (admitted, refused int64) {
	t.Helper()
	start := make(chan struct{})
	var yes, no atomic.Int64
	var wg sync.WaitGroup
	for _, daily := range guards {
		for range perGuard {
			wg.Go(func() {
				<-start
				_, err := daily.AdmitPlan(&plan.Plan{Agent: agentRefund})
				switch {
				case err == nil:
					yes.Add(1)
				case errors.Is(err, ErrRunsPerDay):
					no.Add(1)
				default:
					t.Errorf("got %v, want admitted or runs-per-day-reached", err)
				}
			})
		}
	}
	close(start)
	wg.Wait()
	return yes.Load(), no.Load()
}

// @obligation AC-91
// AC-91: two guards sharing one connector folder, as two independent Daily values over the same Dir, race many new
// runs of one agent at once (a barrier, go test -race). Between them they admit exactly runs.max_per_day and refuse
// the rest with runs-per-day-reached, and the kept count is the most, never more.
func TestAC91TwoGuardsSharingOneFolderNeverAdmitMoreThanTheMostPerDay(t *testing.T) {
	const perGuard = 24
	dir := t.TempDir()
	day := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	guards := []*Daily{guardOver(t, dir, day), guardOver(t, dir, day)}
	admitted, refused := raceAdmissions(t, guards, perGuard)
	if admitted != dailyLimit || refused != 2*perGuard-dailyLimit {
		t.Fatalf("admitted %d, refused %d; want %d admitted between both guards", admitted, refused, dailyLimit)
	}
	for _, daily := range guards {
		if count, err := daily.Count(agentRefund, day); err != nil || count != dailyLimit {
			t.Fatalf("the kept count is %d (%v), want %d", count, err, dailyLimit)
		}
	}
}
