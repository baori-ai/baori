package desktable_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	deskconformance "github.com/baori-ai/baori/runtime/internal/store/conformance/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/desktable"

	_ "modernc.org/sqlite"
)

const noonNanos = 1_795_608_000_000_000_000

func rawDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "desk.db"))
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	statements := append([]string{`CREATE TABLE ticket_answers (run_id TEXT, received INTEGER)`},
		desktable.Steps("INTEGER")...)
	for _, statement := range statements {
		if _, err := db.ExecContext(context.Background(), statement); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func same(query string) string { return query }

// AC-1: the table passes the one front desk suite on its own.
func TestAC1TheTablePassesTheFrontDeskSuite(t *testing.T) {
	deskconformance.Run(t, deskconformance.Harness{Fresh: func(t *testing.T, now func() time.Time) frontdesk.Desk {
		t.Helper()
		return desktable.New(desktable.Dialect{DB: rawDB(t), Q: same, Now: now})
	}})
}

func count(t *testing.T, db *sql.DB) int {
	t.Helper()
	var n int
	if err := db.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM front_desk`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// FR-7 NFR-1: one write sweeps at most one fixed batch of expired rows, oldest expiry first.
func TestFR7AWriteSweepsAtMostOneBatchOfExpiredRows(t *testing.T) {
	noon := time.Unix(0, noonNanos).UTC()
	db := rawDB(t)
	at := noon
	desk := desktable.New(desktable.Dialect{DB: db, Q: same, Now: func() time.Time { return at }})
	for i := range frontdesk.SweepBatch + 5 {
		_, err := desk.Put(context.Background(), frontdesk.Put{Item: frontdesk.Item{
			Key:   frontdesk.Key{Tenant: "t1", Kind: frontdesk.WakeClaim, Name: fmt.Sprint(i)},
			Value: []byte(`1`), ExpiresAt: noon.Add(time.Second),
		}})
		if err != nil {
			t.Fatal(err)
		}
	}
	at = noon.Add(time.Minute)
	k := frontdesk.Key{Tenant: "t1", Kind: frontdesk.RateLimit, Name: "c"}
	if _, err := desk.Increment(context.Background(), k, 1, at.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if left := count(t, db); left != 6 {
		t.Fatalf("one write left %d rows, want the 5 expired past one batch and the new one", left)
	}
}

// AC-12: a desk that cannot be reached answers unreachable on every call, so a caller fails closed.
func TestAC12AnUnreachableTableAnswersUnreachableOnEveryCall(t *testing.T) {
	noon := time.Unix(0, noonNanos).UTC()
	db := rawDB(t)
	desk := desktable.New(desktable.Dialect{DB: db, Q: same, Hex: true, Now: func() time.Time { return noon }})
	k := frontdesk.Key{Tenant: "t\x001", Kind: frontdesk.TicketCheck, Name: "run/path/1"}
	if _, err := desk.Put(context.Background(), frontdesk.Put{Item: frontdesk.Item{
		Key: k, Value: []byte(`1`), ExpiresAt: noon.Add(time.Hour),
	}}); err != nil {
		t.Fatal(err)
	}
	if got, found, err := desk.Get(context.Background(), k); !found || err != nil || got.Key != k {
		t.Fatalf("a hex key read back %+v %v %v", got, found, err)
	}
	_ = db.Close()
	_, put := desk.Put(context.Background(), frontdesk.Put{Item: frontdesk.Item{Key: k, ExpiresAt: noon.Add(time.Hour)}})
	_, _, got := desk.Get(context.Background(), k)
	_, counted := desk.Increment(context.Background(), k, 1, noon.Add(time.Hour))
	gone := desk.Delete(context.Background(), k)
	for _, err := range []error{put, got, counted, gone} {
		if !errors.Is(err, frontdesk.ErrUnreachable) {
			t.Fatalf("a closed table gave %v, want unreachable", err)
		}
	}
}

// AC-6: the way down drops the front desk and the received index, and nothing else.
func TestAC6TheWayDownDropsOnlyTheFrontDeskAndTheReceivedIndex(t *testing.T) {
	db := rawDB(t)
	for _, statement := range desktable.Down() {
		if _, err := db.ExecContext(context.Background(), statement); err != nil {
			t.Fatal(err)
		}
	}
	var left int
	err := db.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM sqlite_master
		WHERE name IN ('front_desk', 'front_desk_expires', 'ticket_answers_received')`).Scan(&left)
	if err != nil || left != 0 {
		t.Fatalf("the way down left %d of the version 11 objects (%v)", left, err)
	}
	if _, err := db.ExecContext(context.Background(), `SELECT run_id FROM ticket_answers`); err != nil {
		t.Fatalf("the way down took ticket_answers: %v", err)
	}
}
