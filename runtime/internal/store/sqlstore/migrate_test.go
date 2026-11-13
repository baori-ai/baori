package sqlstore_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
)

const firstTable = `CREATE TABLE one (id TEXT)`

func rawDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "raw.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestAMigrationThatFailsIsRefusedNamingTheVersionAndKeepsTheOldSchema(t *testing.T) {
	db := rawDB(t)
	steps := [][]string{{firstTable}, {`CREATE TABLE broken (`}}
	_, err := sqlstore.New(context.Background(), db, "raw", sqlstore.Dialect{Steps: steps})
	if err == nil || !strings.Contains(err.Error(), "migrating raw to schema version 2") {
		t.Fatalf("a broken step gave %v", err)
	}
	s, err := sqlstore.New(context.Background(), db, "raw", sqlstore.Dialect{Steps: steps[:1]})
	if err != nil {
		t.Fatalf("reopening at the old schema: %v", err)
	}
	if version, err := s.Version(context.Background()); err != nil || version != 1 {
		t.Fatalf("the schema is at %d (%v), want 1", version, err)
	}
}

func TestABackupThatFailsStopsTheMigrationBeforeAnyStep(t *testing.T) {
	db := rawDB(t)
	first := sqlstore.Dialect{Steps: [][]string{{firstTable}}}
	if _, err := sqlstore.New(context.Background(), db, "raw", first); err != nil {
		t.Fatalf("first: %v", err)
	}
	refused := errors.New("no room for the backup")
	_, err := sqlstore.New(context.Background(), db, "raw", sqlstore.Dialect{
		Steps:         [][]string{{firstTable}, {`CREATE TABLE two (id TEXT)`}},
		BeforeMigrate: func(context.Context, int) error { return refused },
	})
	if !errors.Is(err, refused) {
		t.Fatalf("a failed backup gave %v", err)
	}
}

func TestAStoreOverAClosedDatabaseCannotReadItsVersion(t *testing.T) {
	db := rawDB(t)
	_ = db.Close()
	if _, err := sqlstore.New(context.Background(), db, "raw", sqlstore.Dialect{}); err == nil ||
		!strings.Contains(err.Error(), "reading the schema version of raw") {
		t.Fatalf("a closed database gave %v", err)
	}
}
