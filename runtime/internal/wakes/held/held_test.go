package held_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/heldtable"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/held"

	_ "modernc.org/sqlite"
)

func noon() time.Time { return time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC) }

const storeDSN = "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_txlock=immediate"

func txOf(db *sql.DB) func(context.Context, bool, func(*sql.Tx) error) error {
	return func(ctx context.Context, _ bool, fn func(*sql.Tx) error) error {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if err := fn(tx); err != nil {
			return errors.Join(err, tx.Rollback())
		}
		return tx.Commit()
	}
}

func open(t *testing.T, path string) *heldtable.Table {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+storeDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	table := heldtable.New(heldtable.Embedded(db, txOf(db), func(q string) string { return q }))
	if err := table.Ensure(context.Background()); err != nil {
		t.Fatal(err)
	}
	return table
}

func fresh(t *testing.T) *heldtable.Table {
	t.Helper()
	return open(t, filepath.Join(t.TempDir(), "held.db"))
}

type fired struct {
	wakes   []wakes.Wake
	outcome string
	err     error
}

func (f *fired) fire(_ context.Context, wake wakes.Wake) (string, error) {
	f.wakes = append(f.wakes, wake)
	if f.err != nil {
		return f.outcome, f.err
	}
	return wakes.OutcomeSwept, nil
}

func at(moment time.Time) func() time.Time { return func() time.Time { return moment } }

// @obligation SV-95
// @obligation AC-56
func TestAC56AWakeArmedTwiceUnderOneNameFiresOnceAtItsLastTime(t *testing.T) {
	table := fresh(t)
	s := held.Scheduler{Store: table, Now: at(noon())}
	step := wakes.StepKey{Run: "run1", Path: "a", Attempt: 1}
	first := wakes.ForCheckBack("run1", "a", 1, noon().Add(time.Minute))
	second := wakes.ForCheckBack("run1", "a", 1, noon().Add(2*time.Minute))
	for _, wake := range []wakes.Wake{first, second} {
		if err := s.Once(context.Background(), wake); err != nil {
			t.Fatal(err)
		}
	}
	got := &fired{}
	ticker := held.Ticker{Store: table, Fire: got.fire, Now: at(noon().Add(time.Hour))}
	if _, err := ticker.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(got.wakes) != 1 || !got.wakes[0].At.Equal(second.At) || *got.wakes[0].Step != step {
		t.Fatalf("two arms of one name fired %+v, want one wake at the second time with its step", got.wakes)
	}
}

// @obligation AC-56
func TestAC56ACancelledWakeNeverFires(t *testing.T) {
	table := fresh(t)
	s := held.Scheduler{Store: table, Now: at(noon())}
	wake := wakes.ForPark("run1", noon())
	if err := s.Once(context.Background(), wake); err != nil {
		t.Fatal(err)
	}
	if err := s.Cancel(context.Background(), wake); err != nil {
		t.Fatal(err)
	}
	got := &fired{}
	if _, err := (held.Ticker{Store: table, Fire: got.fire, Now: at(noon())}).Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(got.wakes) != 0 {
		t.Fatalf("a cancelled wake fired: %+v", got.wakes)
	}
}

// @obligation AC-56
func TestAC56ARepeatingWakeFiresAtEachCadenceTimeOnce(t *testing.T) {
	table := fresh(t)
	daily, cadence := wakes.Daily()
	if err := (held.Scheduler{Store: table, Now: at(noon())}).Repeat(context.Background(), daily, cadence); err != nil {
		t.Fatal(err)
	}
	got := &fired{}
	for _, tick := range []time.Time{noon(), noon().Add(15 * time.Hour), noon().Add(15*time.Hour + time.Minute)} {
		if _, err := (held.Ticker{Store: table, Fire: got.fire, Now: at(tick)}).Tick(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	want := time.Date(2026, 11, 29, 3, 0, 0, 0, time.UTC)
	if len(got.wakes) != 1 || !got.wakes[0].At.Equal(want) || got.wakes[0].Name != wakes.DailyName {
		t.Fatalf("the daily wake fired %+v, want once at %s", got.wakes, want)
	}
}

func TestAWakeThatDoesNotFitIsRefusedBeforeAnythingIsHeld(t *testing.T) {
	s := held.Scheduler{Store: fresh(t), Now: at(noon())}
	bad := wakes.Wake{Kind: "other", Name: "x", At: noon()}
	_, cadence := wakes.Daily()
	if err := s.Once(context.Background(), bad); err == nil {
		t.Fatal("a wake of another kind was held")
	}
	if err := s.Repeat(context.Background(), bad, cadence); err == nil {
		t.Fatal("a repeating wake of another kind was held")
	}
}

func TestARepeatingWakeWhoseCadenceNeverFiresIsRefused(t *testing.T) {
	s := held.Scheduler{Store: fresh(t), Now: at(noon())}
	wake := wakes.Wake{Kind: wakes.KindRoute, Name: "route-x"}
	err := s.Repeat(context.Background(), wake, entries.Schedule{Cadence: "never"})
	if !errors.Is(err, held.ErrNoNextTime) {
		t.Fatalf("a cadence with no next time gave %v", err)
	}
}

// @obligation SV-95
// @obligation AC-57
func TestAC57AFreshEmbeddedStoreHoldsNoHeldWakesUntilACloudInstallAsks(t *testing.T) {
	ctx := context.Background()
	opened, err := embedded.Open(ctx, filepath.Join(t.TempDir(), "store", "baori.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = opened.Close() })
	db, tx, q := opened.TableParts()
	var n int
	exists := `SELECT COUNT(*) FROM sqlite_master WHERE name = 'held_wakes'`
	if err := db.QueryRowContext(ctx, exists).Scan(&n); err != nil || n != 0 {
		t.Fatalf("a server store holds the held wakes table (%d, %v)", n, err)
	}
	version, _ := opened.Version(ctx)
	table := heldtable.New(heldtable.Embedded(db, tx, q))
	if err := table.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	if err := (held.Scheduler{Store: table, Now: at(noon())}).Once(ctx, wakes.ForPark("run1", noon())); err != nil {
		t.Fatal(err)
	}
	if after, _ := opened.Version(ctx); after != version {
		t.Fatalf("holding wakes moved the schema version from %d to %d", version, after)
	}
}
