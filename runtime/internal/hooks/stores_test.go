package hooks_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"net/url"
	"path/filepath"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/baori-ai/baori/runtime/internal/hooks/hookscheck"
	"github.com/baori-ai/baori/runtime/internal/store/conformance"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/postgres"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/versiontable"
)

// storesOf gives the memory driver, the knowledge driver and the entry versions of one run database.
func storesOf(s *sqlstore.Store) hookscheck.Stores {
	return hookscheck.Stores{
		Memory: s.Memory("run-database"), Knowledge: s.Knowledge("run-database"),
		Versions: versiontable.Of(s),
	}
}

func freshEmbedded(t *testing.T) hookscheck.Stores {
	t.Helper()
	s, err := embedded.Open(context.Background(), filepath.Join(t.TempDir(), "baori.db"))
	if err != nil {
		t.Fatalf("opening the embedded store: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return storesOf(s.Store)
}

func freshPostgres(t *testing.T) hookscheck.Stores {
	t.Helper()
	address := conformance.PostgresURL(t)
	random := make([]byte, 6)
	_, _ = rand.Read(random)
	name := "baori_hooks_" + hex.EncodeToString(random)
	admin, err := sql.Open("pgx", address)
	if err != nil {
		t.Fatalf("opening the server: %v", err)
	}
	if _, err := admin.ExecContext(context.Background(), `CREATE SCHEMA `+name); err != nil {
		t.Fatalf("creating a schema: %v", err)
	}
	parsed, _ := url.Parse(address)
	query := parsed.Query()
	query.Set("search_path", name)
	parsed.RawQuery = query.Encode()
	s, err := postgres.Open(context.Background(), "store", parsed.String(), postgres.DefaultPool())
	if err != nil {
		t.Fatalf("opening the Postgres store: %v", err)
	}
	t.Cleanup(func() {
		_ = s.Close()
		_, _ = admin.ExecContext(context.Background(), `DROP SCHEMA `+name+` CASCADE`)
		_ = admin.Close()
	})
	return storesOf(s.Store)
}

// bothStores runs a check of the hooks layer over the embedded store and over Postgres.
func bothStores(t *testing.T, check func(t *testing.T, h hookscheck.Harness)) {
	t.Helper()
	t.Run("embedded", func(t *testing.T) { check(t, hookscheck.Harness{Fresh: freshEmbedded}) })
	t.Run("postgres", func(t *testing.T) { check(t, hookscheck.Harness{Fresh: freshPostgres}) })
}
