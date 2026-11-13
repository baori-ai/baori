package postgres_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"net/url"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	memoryconformance "github.com/baori-ai/baori/runtime/internal/memory/conformance"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/conformance"
	"github.com/baori-ai/baori/runtime/internal/store/postgres"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
)

// URLEnv names the server the Postgres suite runs against. Without it the suite reports itself skipped.
const URLEnv = "BAORI_STORE_POSTGRES_URL"

const connection = "orders-db"

// server gives the url of a reachable server, or skips: the suite never passes without one.
func server(t *testing.T) string {
	t.Helper()
	address := os.Getenv(URLEnv)
	if address == "" {
		t.Skip("skipped: set " + URLEnv + " to a Postgres server url to run the Postgres store conformance suite")
	}
	return address
}

// schemaIn makes an empty schema on the server and gives the url that opens the store in it.
func schemaIn(t *testing.T, address string) string {
	t.Helper()
	random := make([]byte, 6)
	_, _ = rand.Read(random)
	name := "baori_test_" + hex.EncodeToString(random)
	db, err := sql.Open("pgx", address)
	if err != nil {
		t.Fatalf("opening the server: %v", err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.ExecContext(context.Background(), `CREATE SCHEMA `+name); err != nil {
		t.Fatalf("creating a schema: %v", err)
	}
	t.Cleanup(func() { dropSchema(address, name) })
	parsed, _ := url.Parse(address)
	query := parsed.Query()
	query.Set("search_path", name)
	parsed.RawQuery = query.Encode()
	return parsed.String()
}

func dropSchema(address, name string) {
	db, err := sql.Open("pgx", address)
	if err != nil {
		return
	}
	defer func() { _ = db.Close() }()
	_, _ = db.ExecContext(context.Background(), `DROP SCHEMA `+name+` CASCADE`)
}

func open(t *testing.T, address string) *postgres.Store {
	t.Helper()
	s, err := postgres.Open(context.Background(), connection, address)
	if err != nil {
		t.Fatalf("opening the store: %v", err)
	}
	return s
}

type opened struct {
	*postgres.Store
	address string
}

func TestAC1AC22StoreConformanceOnPostgres(t *testing.T) {
	address := server(t)
	reopen := func(t *testing.T, s store.Store) store.Store {
		t.Helper()
		held, _ := s.(opened)
		_ = held.Close()
		return opened{open(t, held.address), held.address}
	}
	conformance.Store(t, conformance.Harness{
		Fresh: func(t *testing.T) store.Store {
			t.Helper()
			in := schemaIn(t, address)
			return opened{open(t, in), in}
		},
		Reopen: reopen,
		Crash: func(t *testing.T, s store.Store) store.Store {
			t.Helper()
			held, _ := s.(opened)
			return opened{open(t, held.address), held.address}
		},
	})
}

func TestAC10AC19MemoryConformanceDriverChecksOnPostgres(t *testing.T) {
	address := server(t)
	held := map[*sqlstore.Memory]opened{}
	openDriver := func(in string) wire.Driver {
		s := open(t, in)
		t.Cleanup(func() { _ = s.Close() })
		driver := s.Memory(postgres.Name)
		held[driver] = opened{s, in}
		return driver
	}
	h := memoryconformance.Harness{
		Fresh: func() wire.Driver { return openDriver(schemaIn(t, address)) },
		Restart: func(d wire.Driver) wire.Driver {
			s := held[d.(*sqlstore.Memory)]
			_ = s.Close()
			return openDriver(s.address)
		},
	}
	memoryconformance.Driver(t, h)
	conformance.Retention(t, h.Fresh, h.Restart)
}
