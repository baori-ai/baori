package sqlstore_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/runsearch"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
)

func TestAnEraseThatMeetsARecordItCannotReadOrRewriteFailsAndKeepsTheRun(t *testing.T) {
	for name, breaking := range map[string]string{
		"a step it cannot read":       `UPDATE steps SET doc = '{'`,
		"an event it cannot read":     `UPDATE events SET doc = '{'`,
		"an operation it cannot read": `UPDATE operations SET doc = '{'`,
		"a step it cannot rewrite":    `CREATE TRIGGER refuse BEFORE UPDATE ON steps BEGIN SELECT RAISE(FAIL, 'no'); END`,
		"a run it cannot rewrite":     `CREATE TRIGGER refuse BEFORE UPDATE ON runs BEGIN SELECT RAISE(FAIL, 'no'); END`,
	} {
		t.Run(name, func(t *testing.T) {
			s, raw := seeded(t)
			exec(t, raw, breaking)
			if err := s.EraseContent("r"); err == nil {
				t.Fatal("the erase reported done")
			}
		})
	}
}

// eraseSchema is the part of the schema an erase reads and writes.
func eraseSchema() [][]string {
	return [][]string{{
		`CREATE TABLE runs (ord INTEGER PRIMARY KEY, id TEXT NOT NULL UNIQUE, status TEXT NOT NULL,
		created INTEGER NOT NULL, doc TEXT NOT NULL, plan TEXT NOT NULL)`,
		`CREATE TABLE steps (ord INTEGER PRIMARY KEY, run_id TEXT NOT NULL, path TEXT NOT NULL, doc TEXT NOT NULL,
		UNIQUE (run_id, path))`,
		`CREATE TABLE events (run_id TEXT NOT NULL, seq INTEGER NOT NULL, doc TEXT NOT NULL, PRIMARY KEY (run_id, seq))`,
		`CREATE TABLE operations (ord INTEGER PRIMARY KEY, id TEXT NOT NULL UNIQUE, run_id TEXT NOT NULL,
		status TEXT NOT NULL, doc TEXT NOT NULL)`,
	}, {}, {}, {}, {}, runsearch.Steps("INTEGER", "REAL")}
}

func TestAnEraseWhoseCompactionFailsIsNotReportedDone(t *testing.T) {
	refused := errors.New("the disk is full")
	s, err := sqlstore.New(context.Background(), rawDB(t), "raw", sqlstore.Dialect{
		Steps:   eraseSchema(),
		Compact: func(context.Context, *sql.DB) error { return refused },
	})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	if err := s.CreateRun(store.Run{ID: "r"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := s.EraseContent("r"); !errors.Is(err, refused) {
		t.Fatalf("a failed compaction gave %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	plain, err := sqlstore.New(context.Background(), rawDB(t), "plain", sqlstore.Dialect{Steps: eraseSchema()})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	if err := plain.CreateRun(store.Run{ID: "r"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := plain.EraseContent("r"); err != nil {
		t.Fatalf("an erase with nothing to compact gave %v", err)
	}
}

// TestAC1AnEraseWhoseStepReadStopsPartWayFailsAndWritesNothingBack makes the row iteration of rewrite() fail on its
// second step: a view hands the first step over and turns the second into a malformed JSON error mid-iteration.
func TestAC1AnEraseWhoseStepReadStopsPartWayFailsAndWritesNothingBack(t *testing.T) {
	schema := eraseSchema()
	schema[0][1] = `CREATE TABLE steps_base (run_id TEXT NOT NULL, path TEXT NOT NULL, doc TEXT NOT NULL)`
	schema[0] = append(schema[0],
		`CREATE VIEW steps AS SELECT run_id, path, CASE WHEN path = 'b' THEN json('{') ELSE doc END AS doc
		FROM steps_base`,
		`CREATE TRIGGER steps_write INSTEAD OF UPDATE ON steps BEGIN
		UPDATE steps_base SET doc = NEW.doc WHERE run_id = OLD.run_id AND path = OLD.path; END`)
	db := rawDB(t)
	s, err := sqlstore.New(context.Background(), db, "raw", sqlstore.Dialect{Steps: schema})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	if err := s.CreateRun(store.Run{ID: "r"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	const kept = `{"status":"done","output":{"secret":"kept"}}`
	if _, err := db.ExecContext(context.Background(),
		`INSERT INTO steps_base (run_id, path, doc) VALUES ('r', 'a', ?), ('r', 'b', ?)`, kept, kept); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := s.EraseContent("r"); err == nil {
		t.Fatal("an erase whose step read stopped part way reported done")
	}
	var doc string
	if err := db.QueryRowContext(context.Background(),
		`SELECT doc FROM steps_base WHERE path = 'a'`).Scan(&doc); err != nil {
		t.Fatalf("read back: %v", err)
	}
	if doc != kept {
		t.Fatalf("the first step was written back as %s", doc)
	}
}
