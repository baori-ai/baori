package postgres_test

import (
	"context"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/knowledge/conformance"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/store/postgres"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
)

func TestAC2AC15AC54KnowledgeConformanceDriverChecksOnPostgres(t *testing.T) {
	address := server(t)
	held := map[*sqlstore.Knowledge]opened{}
	openDriver := func(in string) wire.Driver {
		s := open(t, in)
		t.Cleanup(func() { _ = s.Close() })
		driver := s.Knowledge(postgres.Name)
		held[driver] = opened{s, in}
		return driver
	}
	conformance.Driver(t, conformance.Harness{
		Fresh: func() wire.Driver { return openDriver(schemaIn(t, address)) },
		Restart: func(d wire.Driver) wire.Driver {
			s := held[d.(*sqlstore.Knowledge)]
			_ = s.Close()
			return openDriver(s.address)
		},
	})
}

func TestAC51APostgresStoreFromBeforeKnowledgeMigratesInPlaceWithItsMemoryRecordsUnchanged(t *testing.T) {
	in := schemaIn(t, server(t))
	s := open(t, in)
	plantSealed(t, s)
	_ = s.Close()
	before := rawRows(t, in, rawMemory)
	for _, statement := range []string{
		`DROP TABLE IF EXISTS knowledge_vectors`, `DROP TABLE knowledge_passages`, `DROP TABLE knowledge_documents`,
		`DROP TABLE knowledge_sync`,
		`DROP TABLE knowledge_sets`, `DROP TABLE buckets`, `DROP TABLE signin_locks`, `DROP TABLE sign_ins`,
		`DROP TABLE signin_pending`, `UPDATE baori_schema SET version = 2`,
	} {
		exec(t, in, statement)
	}
	again := open(t, in)
	defer func() { _ = again.Close() }()
	if after := rawRows(t, in, rawMemory); after != before {
		t.Fatalf("memory_records changed across the migration:\n%s\n%s", before, after)
	}
	if found, current, err := postgres.Version(context.Background(), connection, in); err != nil || found != current {
		t.Fatalf("the schema is at %d of %d (%v)", found, current, err)
	}
}
