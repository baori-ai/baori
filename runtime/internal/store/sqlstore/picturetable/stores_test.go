package picturetable_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"net/url"
	"path/filepath"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/brain"
	"github.com/baori-ai/baori/runtime/internal/brain/braintest"
	"github.com/baori-ai/baori/runtime/internal/store/conformance"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/postgres"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/picturetable"
)

func overStore(s *sqlstore.Store, settings brain.Settings) *picturetable.Table {
	db, tx, q := s.TableParts()
	return picturetable.New(picturetable.Dialect{DB: db, Tx: tx, Q: q}, settings, nil, nil)
}

func postgresSchema(t *testing.T) string {
	t.Helper()
	address := conformance.PostgresURL(t)
	random := make([]byte, 6)
	_, _ = rand.Read(random)
	name := "baori_picture_" + hex.EncodeToString(random)
	admin, err := sql.Open("pgx", address)
	if err != nil {
		t.Fatalf("opening the server: %v", err)
	}
	t.Cleanup(func() {
		_, _ = admin.ExecContext(context.Background(), `DROP SCHEMA `+name+` CASCADE`)
		_ = admin.Close()
	})
	if _, err := admin.ExecContext(context.Background(), `CREATE SCHEMA `+name); err != nil {
		t.Fatalf("creating a schema: %v", err)
	}
	parsed, _ := url.Parse(address)
	query := parsed.Query()
	query.Set("search_path", name)
	parsed.RawQuery = query.Encode()
	return parsed.String()
}

// @obligation AC-90
// TestThePictureTablesPassTheSuiteOnTheRealStores runs the one picture suite over the embedded store and, when a
// server is given, a Postgres schema at version 14 made for each check.
func TestThePictureTablesPassTheSuiteOnTheRealStores(t *testing.T) {
	t.Run("embedded", func(t *testing.T) {
		braintest.Run(t, braintest.Harness{Fresh: func(t *testing.T, settings brain.Settings) brain.Picture {
			t.Helper()
			s, err := embedded.Open(context.Background(), filepath.Join(t.TempDir(), "baori.db"))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = s.Close() })
			return overStore(s.Store, settings)
		}})
	})
	t.Run("postgres", func(t *testing.T) {
		braintest.Run(t, braintest.Harness{Fresh: func(t *testing.T, settings brain.Settings) brain.Picture {
			t.Helper()
			s, err := postgres.Open(context.Background(), "store", postgresSchema(t), postgres.DefaultPool())
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = s.Close() })
			return overStore(s.Store, settings)
		}})
	})
}
