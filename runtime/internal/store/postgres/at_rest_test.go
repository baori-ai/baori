package postgres_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/memorytest"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/postgres"
)

const (
	canarySubject  = "cust-canary-7731"
	canaryPersonal = "sara.canary@example.com"
)

// plantSealed writes one memory record the way the guard does: the subject known by its keyed digest only and the
// personal field sealed.
func plantSealed(t *testing.T, s *postgres.Store) {
	t.Helper()
	keys := memorytest.Derive(t, make([]byte, 32))
	sealer, err := memory.NewSealer(keys.Seal, rand.Reader)
	if err != nil {
		t.Fatalf("sealer: %v", err)
	}
	key := memory.KeyOf("customer-notes", "customer", memorytest.Digest(t, keys.Digest, "customer", canarySubject))
	key.Tenant = memory.DefaultTenant
	body := wire.Body{Fields: map[string]any{"email": canaryPersonal}, Envelope: wire.Envelope{Written: time.Now().UTC()}}
	sealed, err := sealer.Seal(body, key, map[string]bool{"email": true})
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	result, err := s.Memory(postgres.Name).PutIfVersion(context.Background(), wire.Put{Key: key, Body: sealed})
	if err != nil || result.Outcome != wire.OutcomeStored {
		t.Fatalf("put: %+v (%v)", result, err)
	}
}

// rawMemory reads every column of every memory record as text.
const rawMemory = `SELECT CAST(t AS TEXT) FROM memory_records AS t`

// rawRows reads every row a query gives as text, straight from the server.
func rawRows(t *testing.T, address, query string) string {
	t.Helper()
	db, err := sql.Open("pgx", address)
	if err != nil {
		t.Fatalf("opening the server: %v", err)
	}
	defer func() { _ = db.Close() }()
	rows, err := db.QueryContext(context.Background(), query)
	if err != nil {
		t.Fatalf("reading raw rows: %v", err)
	}
	defer func() { _ = rows.Close() }()
	var all strings.Builder
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatalf("scanning raw rows: %v", err)
		}
		all.WriteString(line + "\n")
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("reading raw rows: %v", err)
	}
	return all.String()
}

func TestAC4NoSubjectIDOrPersonalFieldIsInMemoryRecordsInClearOnPostgres(t *testing.T) {
	address := schemaIn(t, server(t))
	s := open(t, address)
	defer func() { _ = s.Close() }()
	plantSealed(t, s)
	raw := rawRows(t, address, rawMemory)
	if !strings.Contains(raw, "customer-notes") {
		t.Fatalf("the record is not in memory_records, so the check proves nothing")
	}
	for _, canary := range []string{canarySubject, canaryPersonal} {
		if strings.Contains(raw, canary) {
			t.Fatalf("%q is in memory_records in clear", canary)
		}
	}
}

func TestAC8NoSubjectIDOrPersonalFieldIsInTheRunRowsInClearOnPostgres(t *testing.T) {
	address := schemaIn(t, server(t))
	s := open(t, address)
	defer func() { _ = s.Close() }()
	sealer, err := memory.NewSealer(memorytest.Derive(t, make([]byte, 32)).Input, rand.Reader)
	if err != nil {
		t.Fatalf("sealer: %v", err)
	}
	s.SealInputs(sealer)
	input := map[string]any{"customerId": canarySubject, "contact": canaryPersonal}
	if err := s.CreateRun(store.Run{ID: "r-canary", Status: store.RunRunning, Input: input}); err != nil {
		t.Fatalf("create: %v", err)
	}
	raw := rawRows(t, address, `SELECT CAST(t AS TEXT) FROM runs AS t`)
	if !strings.Contains(raw, "r-canary") || !strings.Contains(raw, "sealedInput") {
		t.Fatalf("the run is not in runs sealed, so the check proves nothing")
	}
	for _, canary := range []string{canarySubject, canaryPersonal} {
		if strings.Contains(raw, canary) {
			t.Fatalf("%q is in runs in clear", canary)
		}
	}
	run, _, err := s.LoadRun("r-canary")
	if err != nil || run.Input.(map[string]any)["customerId"] != canarySubject {
		t.Fatalf("the sealed input reads back as %v (%v)", run.Input, err)
	}
}
