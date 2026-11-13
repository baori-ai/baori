package postgres_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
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
	keys := memory.Derive(make([]byte, 32))
	sealer, err := memory.NewSealer(keys.Seal, rand.Reader)
	if err != nil {
		t.Fatalf("sealer: %v", err)
	}
	key := memory.KeyOf("customer-notes", "customer", memory.Digest(keys.Digest, "customer", canarySubject))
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
