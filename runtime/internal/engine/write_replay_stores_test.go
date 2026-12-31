package engine_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/conformance"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/postgres"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

// onSQL runs a check on a bench over each store that keeps its rows in SQL: a fresh embedded file, and an empty schema
// on the Postgres server the environment names. With no server it says that Postgres was not measured.
func onSQL(t *testing.T, check func(b *bench)) {
	t.Helper()
	over := func(name string, open func(t *testing.T) store.Store) {
		t.Run(name, func(t *testing.T) {
			b := &bench{t: t, stub: workertest.New(), store: open(t), hub: events.NewHub(), ids: &countingIDs{}}
			b.engine = b.newEngine(engine.ModeFakes)
			defer b.engine.Close()
			check(b)
		})
	}
	over("embedded", func(t *testing.T) store.Store {
		t.Helper()
		opened, err := embedded.Open(t.Context(), filepath.Join(t.TempDir(), "baori.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = opened.Close() })
		return opened
	})
	address := os.Getenv(conformance.PostgresEnv)
	if address == "" {
		t.Logf("nothing was measured on Postgres: %s names no server", conformance.PostgresEnv)
		return
	}
	over("postgres", func(t *testing.T) store.Store {
		t.Helper()
		opened, err := postgres.Open(t.Context(), "orders-db", emptySchema(t, address), postgres.DefaultPool())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = opened.Close() })
		return opened
	})
}

// emptySchema makes a schema of its own on a server, dropped when the test ends, and gives the address that opens it.
func emptySchema(t *testing.T, address string) string {
	t.Helper()
	name := "baori_test_" + strings.ToLower(rand.Text())
	db, err := sql.Open("pgx", address)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(t.Context(), `CREATE SCHEMA `+name); err != nil {
		t.Fatalf("creating a schema: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `DROP SCHEMA `+name+` CASCADE`)
		_ = db.Close()
	})
	parsed, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	query := parsed.Query()
	query.Set("search_path", name)
	parsed.RawQuery = query.Encode()
	return parsed.String()
}
