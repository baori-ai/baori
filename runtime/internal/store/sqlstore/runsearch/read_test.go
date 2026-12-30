package runsearch_test

import (
	"context"
	"database/sql"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/runsearch"
)

func searchDB(t *testing.T) (*sql.DB, runsearch.DB) {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	runs := `CREATE TABLE runs (ord INTEGER PRIMARY KEY, id TEXT NOT NULL UNIQUE,
		status TEXT NOT NULL, created INTEGER NOT NULL, doc TEXT NOT NULL, plan TEXT NOT NULL)`
	steps := [][]string{{runs}, runsearch.Steps("INTEGER", "REAL")}
	if _, err := sqlstore.New(context.Background(), db, "search", sqlstore.Dialect{Steps: steps}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(context.Background(), `INSERT INTO runs (id, status, created, doc, plan, agent,
		error_code, finished, cost_amount, currency, tokens, cost_called, filled) VALUES
		('r1', 'failed', 10, '{"actor":{"kind":"user","name":"ann"}}', '{}', 'refund', 'x', 20, 0.5, 'EUR', 9, 1, 1),
		('r2', 'completed', 11, '{}', '{}', 'refund', NULL, NULL, 0, NULL, 0, 0, 0)`); err != nil {
		t.Fatal(err)
	}
	plain := func(query string) string { return query }
	return db, runsearch.DB{Query: db, Rewrite: plain, Actor: `COALESCE(json_extract(doc, '$.actor'), '')`}
}

func TestAC22APageCodesAndUnfilledRunsAreReadFromTheColumns(t *testing.T) {
	_, search := searchDB(t)
	ctx := context.Background()
	page, err := search.Page(ctx, store.RunQuery{Limit: 1})
	if err != nil || len(page.Runs) != 1 || page.Runs[0].ID != "r2" || page.Next == "" {
		t.Fatalf("page %+v (%v)", page, err)
	}
	next, err := search.Page(ctx, store.RunQuery{Cursor: page.Next})
	if err != nil || len(next.Runs) != 1 || next.Runs[0].Cost.Amount != 0.5 || next.Runs[0].Finished.IsZero() {
		t.Fatalf("next %+v (%v)", next, err)
	}
}

func TestAC26APageSaysWhoStartedEachRunAndNobodyWhenTheRunNamesNobody(t *testing.T) {
	_, search := searchDB(t)
	page, err := search.Page(context.Background(), store.RunQuery{})
	if err != nil || len(page.Runs) != 2 || page.Runs[1].Actor.Name != "ann" || page.Runs[0].Actor.Kind != "" {
		t.Fatalf("page %+v (%v)", page, err)
	}
}

func TestAC22TheCodesAndTheRunsToFillAreReadFromTheColumns(t *testing.T) {
	_, search := searchDB(t)
	ctx := context.Background()
	codes, err := search.CodeCounts(ctx, []string{agentName})
	if err != nil || len(codes) != 1 || codes[0].Runs != 1 {
		t.Fatalf("codes %v (%v)", codes, err)
	}
	if ids, err := search.Unfilled(ctx, 10); err != nil || len(ids) != 1 || ids[0] != "r2" {
		t.Fatalf("unfilled %v (%v)", ids, err)
	}
}

func TestAClosedDatabaseOrABadCursorFailsEverySearchRead(t *testing.T) {
	db, search := searchDB(t)
	ctx := context.Background()
	if _, err := search.Page(ctx, store.RunQuery{Cursor: "bad"}); err == nil {
		t.Fatal("a bad cursor searched")
	}
	_ = db.Close()
	if _, err := search.Page(ctx, store.RunQuery{}); err == nil {
		t.Fatal("a closed database searched")
	}
	if _, err := search.CodeCounts(ctx, nil); err == nil {
		t.Fatal("a closed database listed codes")
	}
	if _, err := search.Unfilled(ctx, 1); err == nil {
		t.Fatal("a closed database listed runs to fill")
	}
}
