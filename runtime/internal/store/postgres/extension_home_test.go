package postgres_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"net/url"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store/conformance"
	"github.com/baori-ai/baori/runtime/internal/store/postgres"
)

// freshServer makes an empty database on the server, which stands for a server no test has opened yet, and names it in
// the env every Postgres test reads.
func freshServer(t *testing.T) {
	t.Helper()
	address := server(t)
	name := "baori_test_" + strings.ToLower(rand.Text())
	admin, err := sql.Open("pgx", address)
	if err != nil {
		t.Fatalf("opening the server: %v", err)
	}
	if _, err := admin.ExecContext(context.Background(), `CREATE DATABASE `+name); err != nil {
		t.Fatalf("creating a database: %v", err)
	}
	t.Cleanup(func() {
		_, _ = admin.ExecContext(context.Background(), `DROP DATABASE `+name+` WITH (FORCE)`)
		_ = admin.Close()
	})
	fresh, _ := url.Parse(address)
	fresh.Path = "/" + name
	t.Setenv(conformance.PostgresEnv, fresh.String())
}

// AC-37: the vectors of one test outlive the schema of the test that opened a store on the server first.
func TestAC37DroppingTheSchemaThatOpenedFirstKeepsTheVectorsOfAnother(t *testing.T) {
	freshServer(t)
	address := server(t)
	first := schemaIn(t, address)
	_ = open(t, first).Close()
	second := withMeaning(t, true)
	parsed, _ := url.Parse(first)
	dropSchema(address, parsed.Query().Get("search_path"))
	_, _, err := second.Knowledge(postgres.Name).StoreDocument(context.Background(), tenant,
		documentWith("returns.md", "money back", []float64{1, 0, 0}))
	if err != nil {
		t.Fatalf("the dropped schema of another test took the vectors with it: %v", err)
	}
}
