package embedded_test

import (
	"context"
	"database/sql"
	"strconv"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/storetest"
)

func TestEveryTableIndexAndColumnTheEmbeddedStepsMakeCanBeMadeAgain(t *testing.T) {
	for _, statement := range storetest.NotRerunnable(embedded.Steps()) {
		t.Errorf("a step fails when it runs again over a schema that holds it: %s", statement)
	}
}

// recordVersion writes the version a store records and leaves its tables as they are.
func recordVersion(t *testing.T, path string, version int) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.ExecContext(context.Background(), `DELETE FROM baori_schema`); err != nil {
		t.Fatal(err)
	}
	if version == 0 {
		return
	}
	if _, err := db.ExecContext(context.Background(), `INSERT INTO baori_schema VALUES (?)`, version); err != nil {
		t.Fatal(err)
	}
}

func TestAnEmbeddedStoreWhoseVersionIsBehindItsTablesMigratesAgainFromEveryVersion(t *testing.T) {
	path := pathIn(t)
	first := open(t, path)
	current := first.Current()
	_ = first.Close()
	for found := range current {
		t.Run("from version "+strconv.Itoa(found), func(t *testing.T) {
			recordVersion(t, path, found)
			s := open(t, path)
			defer func() { _ = s.Close() }()
			if got := version(t, s); got != current {
				t.Fatalf("the store came back at %d, want %d", got, current)
			}
		})
	}
}
