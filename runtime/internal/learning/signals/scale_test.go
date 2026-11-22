package signals_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/signals"
	"github.com/baori-ai/baori/runtime/internal/learning/signals/signalstest"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/conformance"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/postgres"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/learntable"
)

const (
	scaleAgents = 50
	scaleRuns   = 10_000
)

type opened struct {
	store *sqlstore.Store
	runs  store.Store
	close func()
}

func lessonsOn(s *sqlstore.Store) *learntable.Lessons {
	db, tx, q := s.TableParts()
	return learntable.NewLessons(learntable.Dialect{DB: db, Tx: tx, Q: q})
}

func embeddedStore(t *testing.T) opened {
	t.Helper()
	s, err := embedded.Open(context.Background(), filepath.Join(t.TempDir(), "baori.db"))
	if err != nil {
		t.Fatalf("opening the embedded store: %v", err)
	}
	return opened{store: s.Store, runs: s, close: func() { _ = s.Close() }}
}

func postgresStore(t *testing.T) opened {
	t.Helper()
	address := conformance.PostgresURL(t)
	random := make([]byte, 6)
	_, _ = rand.Read(random)
	name := "baori_scale_" + hex.EncodeToString(random)
	admin, err := sql.Open("pgx", address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = admin.ExecContext(context.Background(), `DROP SCHEMA `+name+` CASCADE`)
		_ = admin.Close()
	})
	if _, err := admin.ExecContext(context.Background(), `CREATE SCHEMA `+name); err != nil {
		t.Fatal(err)
	}
	parsed, _ := url.Parse(address)
	query := parsed.Query()
	query.Set("search_path", name)
	parsed.RawQuery = query.Encode()
	s, err := postgres.Open(context.Background(), "store", parsed.String(), postgres.DefaultPool())
	if err != nil {
		t.Fatal(err)
	}
	return opened{store: s.Store, runs: s, close: func() { _ = s.Close() }}
}

func bothStores(t *testing.T, check func(t *testing.T, o opened)) {
	t.Helper()
	t.Run("embedded", func(t *testing.T) {
		o := embeddedStore(t)
		defer o.close()
		check(t, o)
	})
	t.Run("postgres", func(t *testing.T) {
		o := postgresStore(t)
		defer o.close()
		check(t, o)
	})
}

func scanFleet(t *testing.T, scan *signals.Scanner) {
	t.Helper()
	opts := options()
	opts.Tenant = tenant
	for i := range scaleAgents {
		opts.Agent = fmt.Sprintf("agent%02d", i)
		result, err := scan.Scan(context.Background(), opts)
		if err != nil || result.Partial || result.Pages != scaleRuns/learning.RunPage || result.Numbers.Runs != scaleRuns {
			t.Fatalf("%s: %d pages, %d runs, partial %v, %v", opts.Agent, result.Pages, result.Numbers.Runs,
				result.Partial, err)
		}
	}
}

// @obligation AC-58
// TestMomoCoversFiftyAgentsOfTenThousandRuns scans 50 agents of 10,000 runs each in one week on the embedded and the
// Postgres store: every run is covered in pages of 100 from a resuming cursor, one weekly row is kept per agent, and
// no agent goes above 10 percent of a budget of 1,000 pages.
func TestMomoCoversFiftyAgentsOfTenThousandRuns(t *testing.T) {
	bothStores(t, func(t *testing.T, o opened) {
		t.Helper()
		runs := &signalstest.Synthetic{PerAgent: scaleRuns, Newest: monday().Add(-time.Minute), Cost: 0.001}
		lessons := lessonsOn(o.store)
		scan := scanner(runs, lessons)
		scanFleet(t, scan)
		pages := scaleAgents * scaleRuns / learning.RunPage
		if runs.Pages() != pages || runs.Loads() != scaleAgents*scaleRuns {
			t.Errorf("%d pages and %d runs were read, want %d and %d", runs.Pages(), runs.Loads(), pages,
				scaleAgents*scaleRuns)
		}
		rows, err := lessons.Fleet(context.Background(), tenant, "2026-W01")
		if err != nil || len(rows) != scaleAgents || rows[7].Succeeded != scaleRuns*9/10 {
			t.Errorf("the fleet held %d rows (%v)", len(rows), err)
		}
	})
}

func makeRuns(t *testing.T, s store.Store, count int) {
	t.Helper()
	for i := range count {
		created := monday().Add(-time.Duration(i+1) * time.Minute)
		run := store.Run{ID: fmt.Sprintf("run_%03d", i), Agent: refund, Status: store.RunCompleted, Created: created}
		if err := s.CreateRun(run); err != nil {
			t.Fatal(err)
		}
		started := store.Event{Type: "RUN_STARTED", Agent: refund, Timestamp: events.Stamp{Time: created}}
		if _, err := s.AppendEvent(run.ID, started); err != nil {
			t.Fatal(err)
		}
	}
}

// @obligation AC-56
// @obligation AC-58
// TestARealRunStoreIsReadInPagesOfOneHundred scans runs made in a real store through learning.StoreRuns, resuming
// after a budget stop, on both stores.
func TestARealRunStoreIsReadInPagesOfOneHundred(t *testing.T) {
	bothStores(t, func(t *testing.T, o opened) {
		t.Helper()
		makeRuns(t, o.runs, 250)
		scan := scanner(learning.StoreRuns{Store: o.runs}, lessonsOn(o.store))
		first := options()
		first.Tenant, first.Budget = "default", smallBudget(2)
		one, err := scan.Scan(context.Background(), first)
		if err != nil || !one.Partial || one.Numbers.Runs != 200 {
			t.Fatalf("the first scan read %d runs, partial %v, %v", one.Numbers.Runs, one.Partial, err)
		}
		second := options()
		second.Tenant = "default"
		two, err := scan.Scan(context.Background(), second)
		if err != nil || two.Partial || two.Numbers.Runs != 250 {
			t.Fatalf("the second scan made %d runs, %v", two.Numbers.Runs, err)
		}
	})
}
