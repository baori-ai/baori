package spendtable_test

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/spendtable"

	_ "modernc.org/sqlite"
)

const (
	agent = "refund"
	month = "2026-11"
)

func always(store.MonthTotal) bool { return true }

func rawDB(t *testing.T) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "spend.db")
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)&_txlock=immediate")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	for _, statement := range spendtable.Steps("INTEGER") {
		if _, err := db.ExecContext(context.Background(), statement); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func txOver(db *sql.DB) func(context.Context, bool, func(*sql.Tx) error) error {
	return func(ctx context.Context, _ bool, fn func(*sql.Tx) error) error {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if err := fn(tx); err != nil {
			_ = tx.Rollback()
			return err
		}
		return tx.Commit()
	}
}

func tableOver(db *sql.DB, lockWait string) *spendtable.Table {
	same := func(query string) string { return query }
	return spendtable.New(spendtable.Dialect{DB: db, Tx: txOver(db), Q: same, LockWait: lockWait})
}

func cost(amount float64) *events.Cost {
	return &events.Cost{Money: &plan.Money{Amount: amount, Currency: "EUR"}, TokensOut: 4}
}

func reserve(t *testing.T, table *spendtable.Table, call string, amount float64) {
	t.Helper()
	e := store.SpendEntry{Agent: agent, Month: month, Call: call, Cost: cost(amount)}
	if _, ok, err := table.Reserve(e, always); !ok || err != nil {
		t.Fatalf("reserving %s: %v", call, err)
	}
}

func TestAC67AnUnreadableReservationRefusesEveryCallOfItsMonth(t *testing.T) {
	db := rawDB(t)
	table := tableOver(db, "")
	reserve(t, table, "good", 1)
	unknown := `UPDATE spend_calls SET doc = '{"format": 9}' WHERE call = 'good'`
	if _, err := db.ExecContext(context.Background(), unknown); err != nil {
		t.Fatal(err)
	}
	if _, err := table.Month(agent, month); !errors.Is(err, store.ErrSpendUnreadable) {
		t.Fatalf("reading the month gave %v", err)
	}
	e := store.SpendEntry{Agent: agent, Month: month, Call: "next", Cost: cost(1)}
	if _, ok, err := table.Reserve(e, always); ok || !errors.Is(err, store.ErrSpendUnreadable) {
		t.Fatalf("a reservation beside an unreadable one gave %v, %v", ok, err)
	}
}

func TestAC67AReservationThatIsNotJSONIsUnreadableToo(t *testing.T) {
	db := rawDB(t)
	table := tableOver(db, "")
	reserve(t, table, "good", 1)
	if _, err := db.ExecContext(context.Background(), `UPDATE spend_calls SET doc = 'not json'`); err != nil {
		t.Fatal(err)
	}
	if _, err := table.Month(agent, month); !errors.Is(err, store.ErrSpendUnreadable) {
		t.Fatalf("reading the month gave %v", err)
	}
}

func TestAC68MonthsOlderThanTheLastTwelveArePruned(t *testing.T) {
	db := rawDB(t)
	table := tableOver(db, "")
	for _, at := range []string{"2025-11", "2025-12", month} {
		e := store.SpendEntry{Agent: agent, Month: at, Call: "c" + at, Cost: cost(1)}
		if _, _, err := table.Reserve(e, always); err != nil {
			t.Fatal(err)
		}
		if err := table.Append(store.SpendEntry{Kind: store.SpendStep, Agent: agent, Month: at}); err != nil {
			t.Fatal(err)
		}
	}
	if err := table.Prune(context.Background(), time.Date(2026, 11, 18, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	gone, _ := table.Month(agent, "2025-11")
	kept, _ := table.Month(agent, "2025-12")
	if gone.Steps != 0 || gone.Cost != nil || kept.Steps != 1 || kept.Cost == nil {
		t.Fatalf("after pruning 2025-11 holds %+v and 2025-12 holds %+v", gone, kept)
	}
}

func TestAC68PruningRunsInBatchesUntilEveryOldMonthIsGone(t *testing.T) {
	db := rawDB(t)
	table := tableOver(db, "")
	for i := range 1200 {
		_, err := db.ExecContext(context.Background(),
			`INSERT INTO spend_calls (agent, month, call, open, doc) VALUES (?, '2024-01', ?, 0, '{}')`,
			agent, i)
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := table.Prune(context.Background(), time.Date(2026, 11, 18, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	var left int
	err := db.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM spend_calls`).Scan(&left)
	if err != nil || left != 0 {
		t.Fatalf("%d old calls were left (%v)", left, err)
	}
}

func TestAC65AReservationThatDoesNotFitIsNotWritten(t *testing.T) {
	table := tableOver(rawDB(t), "")
	reserve(t, table, "first", 2)
	e := store.SpendEntry{Agent: agent, Month: month, Call: "second", Cost: cost(2)}
	total, ok, err := table.Reserve(e, func(store.MonthTotal) bool { return false })
	if ok || err != nil || total.Cost.Money.Amount != 2 {
		t.Fatalf("a reservation that did not fit gave %v, %v, %+v", ok, err, total.Cost)
	}
	if now, _ := table.Month(agent, month); now.Cost.Money.Amount != 2 {
		t.Fatalf("the month holds %+v", now.Cost)
	}
}

func TestAC66StepsAndRunTimeAddUpInTheMonth(t *testing.T) {
	table := tableOver(rawDB(t), "")
	for _, e := range []store.SpendEntry{
		{Kind: store.SpendStep, Agent: agent, Month: month},
		{Kind: store.SpendStep, Agent: agent, Month: month},
		{Kind: store.SpendTime, Agent: agent, Month: month, Millis: 1500},
	} {
		if err := table.Append(e); err != nil {
			t.Fatal(err)
		}
	}
	total, err := table.Month(agent, month)
	if err != nil || total.Steps != 2 || total.Time != 1500*time.Millisecond || total.Cost != nil {
		t.Fatalf("the month holds %+v (%v)", total, err)
	}
}

func TestAC66ASettleWithNoCallCountsEveryTimeAndOneWithNoReservationOnce(t *testing.T) {
	table := tableOver(rawDB(t), "")
	for range 2 {
		for _, e := range []store.SpendEntry{
			{Kind: store.SpendSettle, Agent: agent, Month: month, Cost: cost(1)},
			{Kind: store.SpendSettle, Agent: agent, Month: month, Call: "unreserved", Cost: cost(10)},
		} {
			if err := table.Append(e); err != nil {
				t.Fatal(err)
			}
		}
	}
	total, err := table.Month(agent, month)
	if err != nil || total.Cost.Money.Amount != 12 || total.Cost.TokensOut != 12 {
		t.Fatalf("the month holds %+v (%v)", total.Cost, err)
	}
}

func TestAC66AReservationOfTheSameOpenCallIsReplacedNotAdded(t *testing.T) {
	table := tableOver(rawDB(t), "")
	reserve(t, table, "c", 4)
	reserve(t, table, "c", 6)
	if total, _ := table.Month(agent, month); total.Cost.Money.Amount != 6 {
		t.Fatalf("the month holds %+v", total.Cost)
	}
}

func TestAC66AnUnknownEntryKindIsRefused(t *testing.T) {
	err := tableOver(rawDB(t), "").Append(store.SpendEntry{Kind: "gift", Agent: agent, Month: month})
	if err == nil || !strings.Contains(err.Error(), `"gift"`) {
		t.Fatalf("an unknown kind gave %v", err)
	}
}

func TestAC66ALockWaitStatementRunsBeforeEveryWrite(t *testing.T) {
	table := tableOver(rawDB(t), `SELECT missing FROM nowhere`)
	if _, _, err := table.Reserve(store.SpendEntry{Agent: agent, Month: month, Call: "c"}, always); err == nil {
		t.Fatal("a reservation ran without its lock wait")
	}
	table = tableOver(rawDB(t), `PRAGMA busy_timeout = 5000`)
	reserve(t, table, "c", 1)
}

func TestAC67AStoreThatCannotBeReachedRefusesEveryWriteAndRead(t *testing.T) {
	db := rawDB(t)
	table := tableOver(db, "")
	_ = db.Close()
	if _, ok, err := table.Reserve(store.SpendEntry{Agent: agent, Month: month, Call: "c"}, always); ok || err == nil {
		t.Fatalf("a reservation on a closed store gave %v, %v", ok, err)
	}
	for _, kind := range []string{store.SpendStep, store.SpendSettle} {
		if err := table.Append(store.SpendEntry{Kind: kind, Agent: agent, Month: month, Call: "c"}); err == nil {
			t.Fatalf("a %s on a closed store gave no error", kind)
		}
	}
	if _, err := table.Month(agent, month); err == nil {
		t.Fatal("reading a closed store gave no error")
	}
	if err := table.Prune(context.Background(), time.Now()); err == nil {
		t.Fatal("pruning a closed store gave no error")
	}
}

func TestAC67AMissingTableFailsEachStepOfAWrite(t *testing.T) {
	for _, table := range []string{"spend_calls", "spend_months"} {
		db := rawDB(t)
		spend := tableOver(db, "")
		if _, err := db.ExecContext(context.Background(), `DROP TABLE `+table); err != nil {
			t.Fatal(err)
		}
		_, _, reserveErr := spend.Reserve(store.SpendEntry{Agent: agent, Month: month, Call: "c"}, always)
		settleErr := spend.Append(store.SpendEntry{Kind: store.SpendSettle, Agent: agent, Month: month, Call: "c"})
		if reserveErr == nil || settleErr == nil {
			t.Fatalf("without %s: reserve %v, settle %v", table, reserveErr, settleErr)
		}
	}
}

func TestAC67ASettleWhoseMonthRowCannotBeWrittenFails(t *testing.T) {
	db := rawDB(t)
	spend := tableOver(db, "")
	if _, err := db.ExecContext(context.Background(), `DROP TABLE spend_months`); err != nil {
		t.Fatal(err)
	}
	if err := spend.Append(store.SpendEntry{Kind: store.SpendSettle, Agent: agent, Month: month}); err == nil {
		t.Fatal("a settle with no month table gave no error")
	}
}

func TestAC67AWriteWhoseLockWaitFailsIsRefused(t *testing.T) {
	spend := tableOver(rawDB(t), `SELECT missing FROM nowhere`)
	for _, e := range []store.SpendEntry{
		{Kind: store.SpendStep, Agent: agent, Month: month},
		{Kind: store.SpendSettle, Agent: agent, Month: month, Call: "c", Cost: cost(1)},
	} {
		if err := spend.Append(e); err == nil {
			t.Fatalf("a %s ran without its lock wait", e.Kind)
		}
	}
}

func TestAC67ACostThatCannotBeWrittenIsRefused(t *testing.T) {
	spend := tableOver(rawDB(t), "")
	broken := cost(math.NaN())
	if _, ok, err := spend.Reserve(store.SpendEntry{Agent: agent, Month: month, Call: "c", Cost: broken}, always); ok ||
		err == nil {
		t.Fatalf("an unwritable reservation gave %v, %v", ok, err)
	}
	err := spend.Append(store.SpendEntry{Kind: store.SpendSettle, Agent: agent, Month: month, Call: "d", Cost: broken})
	if err == nil {
		t.Fatal("an unwritable settlement gave no error")
	}
}

func TestAC70TheMonthSpendVersionStepsDownOnlyWhenNoSpendIsKept(t *testing.T) {
	db := rawDB(t)
	refuse := func() error {
		tx, err := db.BeginTx(context.Background(), nil)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		return spendtable.RefuseDown(context.Background(), tx, "baori.db")
	}
	if err := refuse(); err != nil {
		t.Fatalf("an empty month spend refused the step down: %v", err)
	}
	if err := tableOver(db, "").Append(store.SpendEntry{Kind: store.SpendStep, Agent: agent, Month: month}); err != nil {
		t.Fatal(err)
	}
	if err := refuse(); !errors.Is(err, spendtable.ErrHoldsSpend) || !strings.Contains(err.Error(), "baori.db") {
		t.Fatalf("a kept month spend gave %v", err)
	}
	for _, statement := range spendtable.Down() {
		if _, err := db.ExecContext(context.Background(), statement); err != nil {
			t.Fatal(err)
		}
	}
	if err := refuse(); err == nil {
		t.Fatal("reading a dropped month spend gave no error")
	}
}
