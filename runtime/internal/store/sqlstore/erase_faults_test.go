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
		"a step it cannot read":    `UPDATE steps SET doc = '{'`,
		"an event it cannot read":  `UPDATE events SET doc = '{'`,
		"a step it cannot rewrite": `CREATE TRIGGER refuse BEFORE UPDATE ON steps BEGIN SELECT RAISE(FAIL, 'no'); END`,
		"a run it cannot rewrite":  `CREATE TRIGGER refuse BEFORE UPDATE ON runs BEGIN SELECT RAISE(FAIL, 'no'); END`,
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
