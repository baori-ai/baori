package retention

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/runfolder"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// startOf is when the fake runs started.

const (
	runDone   = "run_done"
	runFailed = "run_failed"
	runGoing  = "run_going"
)

func startOf() time.Time { return time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC) }

// book is a fake run database: each run's status and the time of its last event.
type book struct {
	runs    map[string]store.Run
	lastAt  map[string]time.Time
	failRun string
}

func (b *book) Runs(status string) ([]store.Run, error) {
	if status == b.failRun {
		return nil, errors.New("the store is down")
	}
	var found []store.Run
	for _, run := range b.runs {
		if run.Status == status {
			found = append(found, run)
		}
	}
	return found, nil
}

func (b *book) Events(runID string, _ int) ([]store.Event, error) {
	at, ok := b.lastAt[runID]
	if !ok {
		return nil, nil
	}
	return []store.Event{{Timestamp: events.Stamp{Time: startOf()}}, {Timestamp: events.Stamp{Time: at}}}, nil
}

func (b *book) set(id, status string, at time.Time) {
	b.runs[id] = store.Run{ID: id, Status: status}
	b.lastAt[id] = at
}

func sweepAt(t *testing.T, b *book, folder runfolder.Folder, now time.Time) []string {
	t.Helper()
	removed, err := Sweep{Folder: folder, Runs: b, Now: func() time.Time { return now }}.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return removed
}

func withFiles(t *testing.T, ids ...string) *runfolder.Inside {
	t.Helper()
	folder := runfolder.NewInside()
	for _, id := range ids {
		for _, name := range []string{"INDEX.md", "NOTES.md", "checked/INDEX.md", "checked/items-0001.json"} {
			if err := folder.Put(context.Background(), id, name, []byte("# "+id)); err != nil {
				t.Fatal(err)
			}
		}
	}
	return folder
}

func TestAC10AFinishedRunsFolderStaysUntilFourteenDaysAndGoesJustAfter(t *testing.T) {
	start := startOf()
	b := &book{runs: map[string]store.Run{}, lastAt: map[string]time.Time{}}
	b.set(runDone, store.RunCompleted, start)
	folder := withFiles(t, runDone)
	if got := sweepAt(t, b, folder, start.Add(14*day-time.Second)); len(got) != 0 {
		t.Errorf("14 days less a second removed %v", got)
	}
	if got := sweepAt(t, b, folder, start.Add(14*day+time.Second)); !slices.Equal(got, []string{runDone}) {
		t.Errorf("14 days and a second removed %v", got)
	}
	names, _ := folder.List(context.Background(), runDone)
	slices.Sort(names)
	if !slices.Equal(names, []string{"INDEX.md", "NOTES.md", runfolder.Swept, "checked/INDEX.md"}) {
		t.Errorf("the folder holds %v, want only its indexes and notes", names)
	}
	if got := sweepAt(t, b, folder, start.Add(20*day)); len(got) != 0 {
		t.Errorf("a later sweep removed %v again", got)
	}
}

func TestAC31AFailedOrParkedRunKeepsItsFilesUntilResolvedPlusThePeriod(t *testing.T) {
	start := startOf()
	b := &book{runs: map[string]store.Run{}, lastAt: map[string]time.Time{}}
	b.set(runFailed, store.RunFailed, start)
	b.set("run_parked", store.RunParked, start)
	folder := withFiles(t, runFailed, "run_parked")
	if got := sweepAt(t, b, folder, start.Add(30*day)); len(got) != 0 {
		t.Errorf("an unresolved failed or parked run lost its files: %v", got)
	}
	resolved := start.Add(30 * day)
	b.set(runFailed, store.RunStopped, resolved)
	b.set("run_parked", store.RunCompleted, resolved)
	if got := sweepAt(t, b, folder, resolved.Add(14*day-time.Second)); len(got) != 0 {
		t.Errorf("a run resolved under 14 days ago lost its files: %v", got)
	}
	got := sweepAt(t, b, folder, resolved.Add(14*day+time.Second))
	slices.Sort(got)
	if !slices.Equal(got, []string{runFailed, "run_parked"}) {
		t.Errorf("14 days after they were resolved the sweep removed %v", got)
	}
}

func TestASweepThatCannotReadTheLeastDaysRemovesNothing(t *testing.T) {
	b := &book{runs: map[string]store.Run{}, lastAt: map[string]time.Time{}}
	b.set(runDone, store.RunCompleted, startOf())
	least, broken := 30, error(nil)
	sweep := Sweep{
		Folder: withFiles(t, runDone), Runs: b, Now: func() time.Time { return startOf().Add(20 * day) },
		Least: func(context.Context) (int, error) { return least, broken },
	}
	if got, err := sweep.Run(context.Background()); err != nil || len(got) != 0 {
		t.Errorf("30 days at the least removed %v after 20, %v", got, err)
	}
	least, broken = 0, errors.New("the run database is down")
	if got, err := sweep.Run(context.Background()); !errors.Is(err, broken) || len(got) != 0 {
		t.Errorf("a number that cannot be read removed %v, %v", got, err)
	}
	broken = nil
	if got, err := sweep.Run(context.Background()); err != nil || len(got) != 1 {
		t.Errorf("no least days removed %v, %v", got, err)
	}
}

func TestAC10ThePlanSetsThePeriodAndTheSweepNamesWhatItCannotRead(t *testing.T) {
	if DaysOf(json.RawMessage(`{"runFolderDays":3}`)) != 3 || DaysOf(nil) != DefaultDays {
		t.Error("the plan's runFolderDays is not the period")
	}
	b := &book{runs: map[string]store.Run{}, lastAt: map[string]time.Time{}}
	start := startOf()
	short := json.RawMessage(`{"runFolderDays":3}`)
	b.runs["run_short"] = store.Run{ID: "run_short", Status: store.RunCompleted, Plan: short}
	b.lastAt["run_short"] = start
	b.runs["run_quiet"] = store.Run{ID: "run_quiet", Status: store.RunCompleted}
	got := sweepAt(t, b, withFiles(t, "run_short"), start.Add(3*day+time.Second))
	if !slices.Equal(got, []string{"run_short"}) {
		t.Errorf("a three-day plan removed %v", got)
	}
	b.failRun = store.RunStopped
	_, err := Sweep{Folder: runfolder.NewInside(), Runs: b, Now: time.Now}.Run(context.Background())
	if err == nil {
		t.Error("a store that cannot be read gave no error")
	}
}

// refusing is a folder that cannot list or cannot remove.
type refusing struct {
	*runfolder.Inside
	list, remove bool
}

func (f refusing) List(ctx context.Context, run string) ([]string, error) {
	if f.list {
		return nil, errors.New("cannot list")
	}
	return f.Inside.List(ctx, run)
}

func (f refusing) Remove(ctx context.Context, run, name string) error {
	if f.remove {
		return errors.New("cannot remove")
	}
	return f.Inside.Remove(ctx, run, name)
}

func TestAC10AFolderThatCannotBeListedOrEmptiedIsNamed(t *testing.T) {
	b := &book{runs: map[string]store.Run{}, lastAt: map[string]time.Time{}}
	b.set(runDone, store.RunCompleted, startOf())
	folders := []refusing{{Inside: withFiles(t, runDone), list: true}, {Inside: withFiles(t, runDone), remove: true}}
	for _, folder := range folders {
		now := func() time.Time { return startOf().Add(15 * day) }
		_, err := Sweep{Folder: folder, Runs: b, Now: now}.Run(context.Background())
		if err == nil || !strings.Contains(err.Error(), runDone) {
			t.Errorf("got %v, want the run named", err)
		}
	}
}

func TestAC30TheSweepFinishesAWaitingErasureBeforeRetentionAndNeverRemovesOneStillWaiting(t *testing.T) {
	ctx := context.Background()
	b := &book{runs: map[string]store.Run{}, lastAt: map[string]time.Time{}}
	b.set(runDone, store.RunCompleted, startOf())
	b.set(runFailed, store.RunFailed, startOf())
	b.set(runGoing, store.RunRunning, startOf())
	folder := withFiles(t, runDone, runFailed, runGoing)
	for _, id := range []string{runDone, runFailed, runGoing} {
		_ = folder.Put(ctx, id, runfolder.Pending, []byte(`{"who":"owner"}`))
	}
	var asked []string
	broken := true
	sweep := Sweep{
		Folder: folder, Runs: b, Now: func() time.Time { return startOf().Add(15 * day) },
		Pending: func(_ context.Context, id string) (bool, error) {
			asked = append(asked, id)
			if broken {
				return false, errors.New("the store is down")
			}
			return true, folder.Remove(ctx, id, runfolder.Pending)
		},
	}
	if _, err := sweep.Run(ctx); err == nil || !strings.Contains(err.Error(), runDone) {
		t.Fatalf("an erasure that could not be finished was not named: %v", err)
	}
	if _, err := folder.Get(ctx, runDone, runfolder.Pending); err != nil {
		t.Fatalf("retention removed an erasure still waiting: %v", err)
	}
	broken, asked = false, nil
	finished, err := sweep.FinishPending(ctx)
	slices.Sort(finished)
	slices.Sort(asked)
	if err != nil || !slices.Equal(finished, []string{runDone, runFailed}) || slices.Contains(asked, runGoing) {
		t.Fatalf("the sweep finished %v and asked %v: %v", finished, asked, err)
	}
	finishesNothingItCannot(t, sweep, b)
}

func finishesNothingItCannot(t *testing.T, sweep Sweep, b *book) {
	t.Helper()
	ctx := context.Background()
	b.failRun = store.RunFailed
	if _, err := sweep.FinishPending(ctx); err == nil {
		t.Fatal("a store that cannot be read gave no error")
	}
	if finished, err := (Sweep{Runs: b}).FinishPending(ctx); finished != nil || err != nil {
		t.Fatalf("a sweep with nothing to finish them finished %v: %v", finished, err)
	}
}
