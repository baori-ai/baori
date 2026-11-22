package learntable_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/learntable"

	_ "modernc.org/sqlite"
)

// @obligation AC-2
// TestARefusalThatCannotReadTheTablesSaysSo reads the refusal over a database with none of the version 14 tables.
func TestARefusalThatCannotReadTheTablesSaysSo(t *testing.T) {
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "bare.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	err = learntable.RefuseDown(context.Background(), tx, "bare")
	if err == nil || !strings.Contains(err.Error(), "reading the version 14 tables of bare") {
		t.Errorf("a bare database gave %v", err)
	}
	if len(learntable.OpenStates()) != 3 {
		t.Errorf("open states %v", learntable.OpenStates())
	}
}
