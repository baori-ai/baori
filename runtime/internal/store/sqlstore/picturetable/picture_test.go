package picturetable_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/brain"
	"github.com/baori-ai/baori/runtime/internal/brain/braintest"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/picturetable"

	_ "modernc.org/sqlite"
)

func rawDB(t *testing.T) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "picture.db")
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)&_txlock=immediate")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	for _, statement := range picturetable.Steps("INTEGER") {
		if _, err := db.ExecContext(context.Background(), statement); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func dialect(db *sql.DB) picturetable.Dialect {
	return picturetable.Dialect{
		DB: db, Q: func(query string) string { return query },
		Tx: func(ctx context.Context, _ bool, fn func(*sql.Tx) error) error {
			tx, err := db.BeginTx(ctx, nil)
			if err != nil {
				return err
			}
			if err := fn(tx); err != nil {
				_ = tx.Rollback()
				return err
			}
			return tx.Commit()
		},
	}
}

func counting() func() string {
	var n atomic.Int64
	return func() string { return "id-" + strconv.FormatInt(n.Add(1), 10) }
}

func tableOver(t *testing.T, settings brain.Settings) (*picturetable.Table, *time.Time) {
	t.Helper()
	clock := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	return picturetable.New(dialect(rawDB(t)), settings, func() time.Time { return clock }, counting()), &clock
}

// @obligation AC-90
// TestThePictureTablesPassTheOnePictureSuite runs the conformance suite over the real tables.
func TestThePictureTablesPassTheOnePictureSuite(t *testing.T) {
	braintest.Run(t, braintest.Harness{Fresh: func(t *testing.T, settings brain.Settings) brain.Picture {
		t.Helper()
		table, _ := tableOver(t, settings)
		return table
	}})
}
