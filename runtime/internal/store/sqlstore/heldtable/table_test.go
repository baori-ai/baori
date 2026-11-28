package heldtable_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/heldtable"

	_ "modernc.org/sqlite"
)

const (
	parkName  = "park-run1"
	dailyName = "sweep-daily"
	kindSweep = "sweep"
)

func noon() time.Time { return time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC) }

func same(query string) string { return query }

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

func fresh(t *testing.T, q func(string) string) (*heldtable.Table, *sql.DB) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "held.db"))
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	table := heldtable.New(heldtable.Embedded(db, txOf(db), q))
	if err := table.Ensure(context.Background()); err != nil {
		t.Fatal(err)
	}
	return table, db
}

func rowCount(t *testing.T, db *sql.DB) int {
	t.Helper()
	var n int
	if err := db.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM held_wakes`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func hold(t *testing.T, table *heldtable.Table, rows ...heldtable.Row) {
	t.Helper()
	for _, row := range rows {
		if err := table.Upsert(context.Background(), row); err != nil {
			t.Fatal(err)
		}
	}
}

func never(heldtable.Row) time.Time { return time.Time{} }

// @obligation SV-95
// @obligation AC-56
func TestAC56ArmingANameAgainReplacesItsOneRow(t *testing.T) {
	table, db := fresh(t, same)
	hold(t, table, heldtable.Row{Name: parkName, Kind: kindSweep, Due: noon()},
		heldtable.Row{Name: parkName, Kind: kindSweep, Due: noon().Add(time.Hour)})
	if n := rowCount(t, db); n != 1 {
		t.Fatalf("two arms of one name held %d rows", n)
	}
	got, err := table.Claim(context.Background(), noon().Add(time.Hour), 10, never)
	if err != nil || len(got) != 1 || !got[0].Due.Equal(noon().Add(time.Hour)) {
		t.Fatalf("the claim gave %+v %v, want the one row at the later time", got, err)
	}
}

// @obligation AC-56
func TestAC56CancellingANameDeletesItsRowAndAMissingNameCountsAsCancelled(t *testing.T) {
	table, db := fresh(t, same)
	hold(t, table, heldtable.Row{Name: parkName, Kind: kindSweep, Due: noon()})
	for range 2 {
		if err := table.Cancel(context.Background(), parkName); err != nil {
			t.Fatal(err)
		}
	}
	if n := rowCount(t, db); n != 0 {
		t.Fatalf("a cancelled name left %d rows", n)
	}
}

// @obligation AC-56
func TestAC56AClaimDeletesOneBoundedBatchOfDueRowsOldestFirst(t *testing.T) {
	table, db := fresh(t, same)
	hold(t, table, heldtable.Row{Name: "c", Kind: kindSweep, Due: noon().Add(-time.Minute)},
		heldtable.Row{Name: "a", Kind: kindSweep, Due: noon().Add(-3 * time.Minute)},
		heldtable.Row{Name: "b", Kind: kindSweep, Due: noon().Add(-2 * time.Minute)},
		heldtable.Row{Name: "later", Kind: kindSweep, Due: noon().Add(time.Minute)})
	got, err := table.Claim(context.Background(), noon(), 2, never)
	if err != nil || len(got) != 2 {
		t.Fatalf("the claim gave %+v %v", got, err)
	}
	names := map[string]bool{got[0].Name: true, got[1].Name: true}
	if !names["a"] || !names["b"] {
		t.Fatalf("the claim took %v, want the two oldest due rows a and b", names)
	}
	if n := rowCount(t, db); n != 2 {
		t.Fatalf("the claim left %d rows, want the one due row past the batch and the one not yet due", n)
	}
}

// @obligation AC-56
func TestAC56TheDueTimeReadOfAClaimGoesThroughTheDueIndex(t *testing.T) {
	_, db := fresh(t, same)
	rows, err := db.QueryContext(context.Background(), `EXPLAIN QUERY PLAN SELECT name FROM held_wakes
		WHERE due_at <= 1 ORDER BY due_at, name LIMIT 10`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	plan := ""
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		plan += detail + "\n"
	}
	if !strings.Contains(plan, "held_wakes_due") {
		t.Fatalf("the due-time read does not use the due index:\n%s", plan)
	}
}

// @obligation AC-56
func TestAC56AClaimedRepeatingRowIsHeldAgainAtItsNextTimeInTheSameWrite(t *testing.T) {
	table, db := fresh(t, same)
	hold(t, table, heldtable.Row{Name: dailyName, Kind: kindSweep, Due: noon(), Cadence: `{"cadence":"daily"}`},
		heldtable.Row{Name: "route-x", Kind: "route", Due: noon(), Cadence: `{"cadence":"none"}`})
	next := func(row heldtable.Row) time.Time {
		if row.Name == dailyName {
			return noon().Add(24 * time.Hour)
		}
		return time.Time{}
	}
	if got, err := table.Claim(context.Background(), noon(), 10, next); err != nil || len(got) != 2 {
		t.Fatalf("the claim gave %+v %v", got, err)
	}
	if n := rowCount(t, db); n != 1 {
		t.Fatalf("after the claim %d rows are held, want only the repeating row with a next time", n)
	}
	got, err := table.Claim(context.Background(), noon().Add(24*time.Hour), 10, never)
	if err != nil || len(got) != 1 || got[0].Name != dailyName || got[0].Cadence == "" {
		t.Fatalf("the next day's claim gave %+v %v", got, err)
	}
}

// @obligation AC-56
func TestAC56ARestoreKeepsAWakeArmedAgainSinceTheClaim(t *testing.T) {
	table, _ := fresh(t, same)
	hold(t, table, heldtable.Row{Name: parkName, Kind: kindSweep, Due: noon().Add(time.Hour)})
	earlier := heldtable.Row{Name: parkName, Kind: kindSweep, Due: noon()}
	if err := table.Restore(context.Background(), earlier); err != nil {
		t.Fatal(err)
	}
	if got, err := table.Claim(context.Background(), noon(), 10, never); err != nil || len(got) != 0 {
		t.Fatalf("a restore replaced the newer arm: %+v %v", got, err)
	}
	free := heldtable.Row{Name: "free", Kind: kindSweep, Due: noon(), Tries: 2}
	if err := table.Restore(context.Background(), free); err != nil {
		t.Fatal(err)
	}
	if got, _ := table.Claim(context.Background(), noon(), 10, never); len(got) != 1 || got[0].Tries != 2 {
		t.Fatalf("a restore of a free name gave %+v, want it held with its tries", got)
	}
}

func objects(t *testing.T, db *sql.DB, names ...string) int {
	t.Helper()
	var n int
	query := `SELECT COUNT(*) FROM sqlite_master WHERE name IN ('` + strings.Join(names, `', '`) + `')`
	if err := db.QueryRowContext(context.Background(), query).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// @obligation SV-95
// @obligation AC-57
func TestAC57TheStepsOnlyAddTheHeldTableAndTheWayDownDropsOnlyIt(t *testing.T) {
	table, db := fresh(t, same)
	if _, err := db.ExecContext(context.Background(), `CREATE TABLE runs (id TEXT)`); err != nil {
		t.Fatal(err)
	}
	for _, statement := range append(heldtable.Steps("INTEGER"), heldtable.Down()...) {
		if !strings.Contains(statement, "IF NOT EXISTS held_wakes") && !strings.Contains(statement, "IF EXISTS held_wakes") {
			t.Fatalf("a held wakes step touches more than its own table: %s", statement)
		}
	}
	if err := table.Ensure(context.Background()); err != nil {
		t.Fatalf("applying the steps again failed: %v", err)
	}
	if err := table.Drop(context.Background()); err != nil {
		t.Fatal(err)
	}
	if left := objects(t, db, "held_wakes", "held_wakes_due"); left != 0 {
		t.Fatalf("the way down left %d held wakes objects", left)
	}
	if objects(t, db, "runs") != 1 {
		t.Fatal("the way down took another table")
	}
}

// @obligation AC-57
func TestAC57ThePostgresDialectSkipsRowsAnotherClaimHolds(t *testing.T) {
	seen := []string{}
	strip := func(query string) string {
		seen = append(seen, query)
		return strings.Replace(query, " FOR UPDATE SKIP LOCKED", "", 1)
	}
	db, _ := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "pg.db"))
	t.Cleanup(func() { _ = db.Close() })
	table := heldtable.New(heldtable.Postgres(db, txOf(db), strip))
	if err := table.Ensure(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := table.Claim(context.Background(), noon(), 10, never); err != nil {
		t.Fatal(err)
	}
	if last := seen[len(seen)-1]; !strings.Contains(last, "LIMIT ? FOR UPDATE SKIP LOCKED) RETURNING") {
		t.Fatalf("the Postgres claim does not skip locked rows: %s", last)
	}
}

func TestEveryCallToAClosedDatabaseAnswersUnreachable(t *testing.T) {
	table, db := fresh(t, same)
	_ = db.Close()
	ctx := context.Background()
	row := heldtable.Row{Name: "x", Kind: kindSweep, Due: noon()}
	_, claimed := table.Claim(ctx, noon(), 1, never)
	for _, err := range []error{
		table.Upsert(ctx, row), table.Restore(ctx, row), table.Cancel(ctx, "x"), claimed,
		table.Ensure(ctx), table.Drop(ctx),
	} {
		if !errors.Is(err, heldtable.ErrUnreachable) {
			t.Fatalf("a closed database gave %v, want unreachable", err)
		}
	}
}

func TestAClaimWhoseRepeatCannotBeHeldAgainChangesNothing(t *testing.T) {
	broken := func(query string) string {
		if strings.HasSuffix(query, "DO NOTHING") {
			return "NOT SQL"
		}
		return query
	}
	table, db := fresh(t, broken)
	hold(t, table, heldtable.Row{Name: dailyName, Kind: kindSweep, Due: noon(), Cadence: `{}`})
	_, err := table.Claim(context.Background(), noon(), 10, func(heldtable.Row) time.Time { return noon().Add(time.Hour) })
	if !errors.Is(err, heldtable.ErrUnreachable) || rowCount(t, db) != 1 {
		t.Fatalf("a failed re-hold gave %v and left %d rows, want unreachable and the row kept", err, rowCount(t, db))
	}
}

func TestARowThatCannotBeReadFailsTheClaimAndKeepsIt(t *testing.T) {
	table, db := fresh(t, same)
	_, err := db.ExecContext(context.Background(), `INSERT INTO held_wakes (name, kind, due_at, tries)
		VALUES ('bad', 'sweep', 1, 'many')`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := table.Claim(context.Background(), noon(), 10, never); !errors.Is(err, heldtable.ErrUnreachable) {
		t.Fatalf("an unreadable row gave %v", err)
	}
	if rowCount(t, db) != 1 {
		t.Fatal("a failed claim deleted the row")
	}
}
