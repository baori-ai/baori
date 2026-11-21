package gatetables_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/gatetables"

	_ "modernc.org/sqlite"
)

func TestTablesShareOneDatabase(t *testing.T) {
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "run.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	tables := gatetables.New(db, func(q string) string { return q }, "INTEGER")
	ctx := context.Background()
	if first, err := tables.UsedLinks().Spend(ctx, "l", time.Now().Add(time.Hour)); err != nil || !first {
		t.Fatalf("spend %v, %v", first, err)
	}
	if _, err := tables.Challenges().Challenge(ctx, "none"); err == nil {
		t.Fatal("an unknown challenge was found")
	}
}
