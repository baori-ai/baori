//go:build dockerproofs

package dataapi_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	knowledgeconformance "github.com/baori-ai/baori/runtime/internal/knowledge/conformance"
	knowledgewire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	memoryconformance "github.com/baori-ai/baori/runtime/internal/memory/conformance"
	memorywire "github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/checkpoints"
	"github.com/baori-ai/baori/runtime/internal/store/conformance"
	"github.com/baori-ai/baori/runtime/internal/store/conformance/loops"
	"github.com/baori-ai/baori/runtime/internal/store/dataapi"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
)

// The gates for the layer-2 emulator run: the Data API endpoint the section 11.2 compose exposes, and a direct
// Postgres url to the same engine, used only to create an isolated database per store. Both unset means a clean skip.
const (
	endpointEnv = "BAORI_TEST_DATA_API_ENDPOINT"
	adminEnv    = "BAORI_STORE_POSTGRES_URL"
)

func emulator(t *testing.T) (string, *sql.DB) {
	t.Helper()
	endpoint, admin := os.Getenv(endpointEnv), os.Getenv(adminEnv)
	if endpoint == "" || admin == "" {
		t.Fatalf("the dockerproofs build needs %s and %s set (the docker compose layer)", endpointEnv, adminEnv)
	}
	db, err := sql.Open("pgx", admin)
	if err != nil {
		t.Fatalf("the admin connection: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return endpoint, db
}

func getenv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

// freshDatabase makes an isolated database on the engine and drops it after the test, so each store starts clean.
func freshDatabase(t *testing.T, admin *sql.DB) string {
	t.Helper()
	raw := make([]byte, 6)
	_, _ = rand.Read(raw)
	name := "da_" + hex.EncodeToString(raw)
	if _, err := admin.Exec(`CREATE DATABASE ` + name); err != nil {
		t.Fatalf("creating the test database: %v", err)
	}
	t.Cleanup(func() { _, _ = admin.Exec(`DROP DATABASE IF EXISTS ` + name + ` WITH (FORCE)`) })
	return name
}

type openedStore struct {
	*dataapi.Store
	endpoint string
	database string
}

func openOn(t *testing.T, endpoint, database string) openedStore {
	t.Helper()
	s, err := dataapi.Open(context.Background(), "aurora-"+database, dataapi.Config{
		Endpoint: endpoint, Region: "us-east-1", Database: database,
		ResourceARN: getenv("BAORI_TEST_DATA_API_RESOURCE_ARN", "arn:aws:rds:us-east-1:000000000000:cluster:baori"),
		SecretARN:   getenv("BAORI_TEST_DATA_API_SECRET_ARN", "arn:aws:secretsmanager:us-east-1:000000000000:secret:baori"),
		Env: func(key string) string {
			return map[string]string{"AWS_ACCESS_KEY_ID": "local", "AWS_SECRET_ACCESS_KEY": "local"}[key]
		},
	})
	if err != nil {
		t.Fatalf("opening the Data API store: %v", err)
	}
	return openedStore{Store: s, endpoint: endpoint, database: database}
}

// Proves AC-2.
// TestAC2TheDataAPIStorePassesTheConformanceHarnessAndEveryTableSuite proves pass mark 2: the Data API store over the
// shared migrations and the reused Postgres dialect passes the conformance harness and the per-table suites against the
// emulator over a Postgres and pgvector container, including vector values as their text cast.
func TestAC2TheDataAPIStorePassesTheConformanceHarnessAndEveryTableSuite(t *testing.T) {
	endpoint, admin := emulator(t)
	reopen := func(t *testing.T, s store.Store) store.Store {
		held := s.(openedStore)
		_ = held.Close()
		return openOn(t, held.endpoint, held.database)
	}
	conformance.Store(t, conformance.Harness{
		Fresh: func(t *testing.T) store.Store {
			return openOn(t, endpoint, freshDatabase(t, admin))
		},
		Reopen: reopen,
		Crash:  func(t *testing.T, s store.Store) store.Store { return reopen(t, s) },
		Second: func(t *testing.T, s store.Store) store.Store {
			held := s.(openedStore)
			return openOn(t, held.endpoint, held.database)
		},
	})
}

// TestAC2TheMemoryRecordsRoundTripTheirSealedPersonalFields proves a sealed personal field rides the Data API schema
// unchanged, through the memory records conformance driver and its retention suite.
func TestAC2TheMemoryRecordsRoundTripTheirSealedPersonalFields(t *testing.T) {
	endpoint, admin := emulator(t)
	held := map[*sqlstore.Memory]openedStore{}
	open := func() memorywire.Driver {
		s := openOn(t, endpoint, freshDatabase(t, admin))
		t.Cleanup(func() { _ = s.Close() })
		driver := s.Memory(dataapi.Name)
		held[driver] = s
		return driver
	}
	h := memoryconformance.Harness{
		Fresh: func() memorywire.Driver { return open() },
		Restart: func(d memorywire.Driver) memorywire.Driver {
			s := held[d.(*sqlstore.Memory)]
			_ = s.Close()
			return reopenMemory(t, s, held)
		},
	}
	memoryconformance.Driver(t, h)
	conformance.Retention(t, h.Fresh, h.Restart)
}

func reopenMemory(t *testing.T, s openedStore, held map[*sqlstore.Memory]openedStore) memorywire.Driver {
	again := openOn(t, s.endpoint, s.database)
	t.Cleanup(func() { _ = again.Close() })
	driver := again.Memory(dataapi.Name)
	held[driver] = again
	return driver
}

// TestAC2TheKnowledgePassagesSearchByMeaningThroughTheVectorTextCast proves the knowledge passages table, including a
// vector value that rides in and out as its text cast, passes the knowledge conformance driver (search by meaning).
func TestAC2TheKnowledgePassagesSearchByMeaningThroughTheVectorTextCast(t *testing.T) {
	endpoint, admin := emulator(t)
	held := map[*sqlstore.Knowledge]openedStore{}
	open := func() knowledgewire.Driver {
		s := openOn(t, endpoint, freshDatabase(t, admin))
		t.Cleanup(func() { _ = s.Close() })
		driver := s.Knowledge(dataapi.Name)
		held[driver] = s
		return driver
	}
	knowledgeconformance.Driver(t, knowledgeconformance.Harness{
		Fresh: func() knowledgewire.Driver { return open() },
		Restart: func(d knowledgewire.Driver) knowledgewire.Driver {
			s := held[d.(*sqlstore.Knowledge)]
			_ = s.Close()
			again := openOn(t, s.endpoint, s.database)
			t.Cleanup(func() { _ = again.Close() })
			driver := again.Knowledge(dataapi.Name)
			held[driver] = again
			return driver
		},
	})
}

// TestAC2TheLoopAndCheckpointTablesPassTheCheckpointSuite proves the Phase C loop and Checkpoint tables pass over the
// Data API.
func TestAC2TheLoopAndCheckpointTablesPassTheCheckpointSuite(t *testing.T) {
	endpoint, admin := emulator(t)
	loops.Run(t, loops.Harness{Fresh: func(t *testing.T) checkpoints.Book {
		s := openOn(t, endpoint, freshDatabase(t, admin))
		t.Cleanup(func() { _ = s.Close() })
		return s.Checkpoints()
	}})
}
