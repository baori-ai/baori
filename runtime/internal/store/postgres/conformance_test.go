package postgres_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"net/url"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	memoryconformance "github.com/baori-ai/baori/runtime/internal/memory/conformance"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/checkpoints"
	"github.com/baori-ai/baori/runtime/internal/store/conformance"
	"github.com/baori-ai/baori/runtime/internal/store/conformance/claims"
	"github.com/baori-ai/baori/runtime/internal/store/conformance/controls"
	deskconformance "github.com/baori-ai/baori/runtime/internal/store/conformance/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/store/conformance/loops"
	"github.com/baori-ai/baori/runtime/internal/store/conformance/operatortables"
	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/store/postgres"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
)

const connection = "orders-db"

func server(t *testing.T) string {
	t.Helper()
	return conformance.PostgresURL(t)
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
	s, err := postgres.Open(context.Background(), connection, address, postgres.DefaultPool())
	if err != nil {
		t.Fatalf("opening the store: %v", err)
	}
	if s.Connection() != connection {
		t.Fatalf("the store was opened under %s, want %s", s.Connection(), connection)
	}
	return s
}

type opened struct {
	*postgres.Store
	address string
}

// AC-1 AC-22.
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
		Second: func(t *testing.T, s store.Store) store.Store {
			t.Helper()
			held, _ := s.(opened)
			return opened{open(t, held.address), held.address}
		},
	})
}

// AC-10 AC-19.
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

func TestAC62SignInConformanceOnPostgres(t *testing.T) {
	address := server(t)
	another := func(t *testing.T, s store.SignIns) store.SignIns {
		t.Helper()
		held, _ := s.(opened)
		return opened{open(t, held.address), held.address}
	}
	conformance.SignIns(t, conformance.SignInHarness{
		Fresh: func(t *testing.T) store.SignIns {
			t.Helper()
			in := schemaIn(t, address)
			made := opened{open(t, in), in}
			t.Cleanup(func() { _ = made.Close() })
			return made
		},
		Reopen: func(t *testing.T, s store.SignIns) store.SignIns {
			t.Helper()
			_ = s.(opened).Close()
			return another(t, s)
		},
		Second: another,
	})
}

func TestAC121ClaimsConformanceOnPostgres(t *testing.T) {
	address := server(t)
	claims.Run(t, claims.Harness{
		Fresh: func(t *testing.T) store.Store {
			t.Helper()
			in := schemaIn(t, address)
			return opened{open(t, in), in}
		},
		Second: func(t *testing.T, s store.Store) store.Store {
			t.Helper()
			held, _ := s.(opened)
			return opened{open(t, held.address), held.address}
		},
	})
}

// AC-26: the controls conformance suite passes on Postgres.
func TestAC26ControlsConformanceOnPostgres(t *testing.T) {
	address := server(t)
	controls.Run(t, controls.Harness{
		Fresh: func(t *testing.T) store.Store {
			t.Helper()
			in := schemaIn(t, address)
			return opened{open(t, in), in}
		},
		Second: func(t *testing.T, s store.Store) store.Store {
			t.Helper()
			held, _ := s.(opened)
			return opened{open(t, held.address), held.address}
		},
		StepDown: func(ctx context.Context, s store.Store) error {
			held, _ := s.(opened)
			for range held.Current() - 10 {
				if err := held.StepDown(ctx); err != nil {
					return err
				}
			}
			return held.StepDown(ctx)
		},
	})
}

// AC-1: the front desk conformance suite passes on Postgres.
func TestAC1FrontDeskConformanceOnPostgres(t *testing.T) {
	address := server(t)
	deskconformance.Run(t, deskconformance.Harness{Fresh: func(t *testing.T, now func() time.Time) frontdesk.Desk {
		t.Helper()
		return open(t, schemaIn(t, address)).FrontDesk(now)
	}})
}

// AC-1 AC-2 AC-33: the checkpoint suite passes on Postgres.
func TestAC1AC2AC33CheckpointConformanceOnPostgres(t *testing.T) {
	address := server(t)
	loops.Run(t, loops.Harness{Fresh: func(t *testing.T) checkpoints.Book {
		t.Helper()
		return open(t, schemaIn(t, address)).Checkpoints()
	}})
}

// AC-99, AC-103 and AC-106: the folder days and the kept and pulled releases read the same on two handles.
func TestAC99AC103AC106TheOperatorTablesOnPostgres(t *testing.T) {
	in := schemaIn(t, server(t))
	first, second := open(t, in), open(t, in)
	t.Cleanup(func() { _, _ = first.Close(), second.Close() })
	operatortables.Run(t, first, second)
}
