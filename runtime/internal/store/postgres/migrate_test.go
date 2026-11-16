package postgres_test

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store/postgres"
	"github.com/baori-ai/baori/runtime/internal/store/schema"
)

func exec(t *testing.T, address, statement string) {
	t.Helper()
	db, err := sql.Open("pgx", address)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.ExecContext(context.Background(), statement); err != nil {
		t.Fatalf("%s: %v", statement, err)
	}
}

// windBackTo puts a store at an older schema version: every later version's tables, indexes and columns go, then the
// version it records says so.
func windBackTo(t *testing.T, address string, current, version int) {
	t.Helper()
	for later := current; later > version; later-- {
		statements, known := postgres.WindBack(later)
		if !known {
			t.Fatalf("schema version %d has no wind back for the tests", later)
		}
		for _, statement := range statements {
			exec(t, address, statement)
		}
	}
	exec(t, address, `UPDATE baori_schema SET version = `+strconv.Itoa(version))
}

func TestAC4AC22APostgresSchemaBehindMigratesForward(t *testing.T) {
	in := schemaIn(t, server(t))
	s := open(t, in)
	_ = s.Close()
	windBackTo(t, in, s.Current(), 1)
	found, current, err := postgres.Version(context.Background(), connection, in)
	if err != nil || found != current || current != s.Current() {
		t.Fatalf("a schema behind came back at %d of %d (%v)", found, current, err)
	}
	exec(t, in, `SELECT agent, filled FROM runs`)
	exec(t, in, `SELECT 1 FROM buckets`)
}

func TestAC4AC22APostgresSchemaAheadIsRefusedWithASentence(t *testing.T) {
	in := schemaIn(t, server(t))
	_ = open(t, in).Close()
	exec(t, in, `UPDATE baori_schema SET version = 99`)
	_, err := postgres.Open(context.Background(), connection, in, postgres.DefaultPool())
	said := ""
	if err != nil {
		said = err.Error()
	}
	if !errors.Is(err, schema.ErrAhead) || !strings.Contains(said, connection) || strings.Contains(said, in) {
		t.Fatalf("a schema ahead gave %v", err)
	}
	if _, _, err := postgres.Version(context.Background(), connection, in); !errors.Is(err, schema.ErrAhead) {
		t.Fatalf("doctor's version read of a schema ahead gave %v", err)
	}
}

const secret = "planted-for-this-test"

func TestAC22AnUnreachableServerIsASentenceThatNamesOnlyTheConnection(t *testing.T) {
	address := "postgres://baori:" + secret + "@127.0.0.1:1/none?sslmode=disable&connect_timeout=1"
	_, err := postgres.Open(context.Background(), connection, address, postgres.DefaultPool())
	if !errors.Is(err, postgres.ErrUnreachable) || strings.Contains(err.Error(), secret) ||
		strings.Contains(err.Error(), "127.0.0.1") || !strings.Contains(err.Error(), connection) {
		t.Fatalf("an unreachable server gave %v", err)
	}
	if _, err := postgres.Open(context.Background(), connection, "::not a url", postgres.DefaultPool()); err == nil ||
		strings.Contains(err.Error(), "not a url") {
		t.Fatalf("a bad url gave %v", err)
	}
}

func TestTD01M75WA8Y1Ac31APostgresStoreStepsDownToVersionThreeWithoutItsBuckets(t *testing.T) {
	in := schemaIn(t, server(t))
	s := open(t, in)
	for range s.Current() - 3 {
		if err := s.StepDown(context.Background()); err != nil {
			t.Fatalf("stepping down: %v", err)
		}
	}
	_ = s.Close()
	db, err := sql.Open("pgx", in)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	var version int
	if err := db.QueryRowContext(context.Background(), `SELECT version FROM baori_schema`).Scan(&version); err != nil ||
		version != 3 {
		t.Fatalf("the store is at %d (%v), want 3", version, err)
	}
	if _, err := db.ExecContext(context.Background(), `SELECT 1 FROM buckets`); err == nil {
		t.Error("the buckets table outlived the step down")
	}
}
