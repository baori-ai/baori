package runtenant_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/conformance"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/postgres"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/runtenant"
)

// kept is one store under test with the raw handle its runs table is read through.
type kept struct {
	store *sqlstore.Store
	db    *sql.DB
	q     func(string) string
}

func embeddedStore(t *testing.T) kept {
	t.Helper()
	s, err := embedded.Open(context.Background(), filepath.Join(t.TempDir(), "baori.db"))
	if err != nil {
		t.Fatalf("opening the embedded store: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	db, _, q := s.TableParts()
	return kept{store: s.Store, db: db, q: q}
}

func postgresStore(t *testing.T) kept {
	t.Helper()
	address := conformance.PostgresURL(t)
	random := make([]byte, 6)
	_, _ = rand.Read(random)
	schema := "baori_tenant_" + hex.EncodeToString(random)
	admin, err := sql.Open("pgx", address)
	if err != nil {
		t.Fatalf("opening the server: %v", err)
	}
	t.Cleanup(func() {
		_, _ = admin.ExecContext(context.Background(), `DROP SCHEMA `+schema+` CASCADE`)
		_ = admin.Close()
	})
	if _, err := admin.ExecContext(context.Background(), `CREATE SCHEMA `+schema); err != nil {
		t.Fatalf("creating a schema: %v", err)
	}
	parsed, _ := url.Parse(address)
	query := parsed.Query()
	query.Set("search_path", schema)
	parsed.RawQuery = query.Encode()
	s, err := postgres.Open(context.Background(), "store", parsed.String(), postgres.DefaultPool())
	if err != nil {
		t.Fatalf("opening the Postgres store: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	db, _, q := s.TableParts()
	return kept{store: s.Store, db: db, q: q}
}

func runOf(id, tenant string) store.Run {
	return store.Run{
		ID: id, Agent: "refund", Tenant: tenant, Status: store.RunRunning,
		Created: time.Date(2026, 11, 22, 9, 0, 0, 0, time.UTC),
	}
}

func columnOf(t *testing.T, k kept, id string) string {
	t.Helper()
	var tenant string
	err := k.db.QueryRowContext(context.Background(), k.q(`SELECT tenant FROM runs WHERE id = ?`), id).
		Scan(&tenant)
	if err != nil {
		t.Fatalf("reading the tenant column of %s: %v", id, err)
	}
	return tenant
}

func keepsTenants(t *testing.T, k kept) {
	t.Helper()
	want := map[string]string{"run-plain": runtenant.Default, "run-acme": "acme"}
	for id, tenant := range map[string]string{"run-plain": "", "run-acme": "acme"} {
		if err := k.store.CreateRun(runOf(id, tenant)); err != nil {
			t.Fatalf("creating %s: %v", id, err)
		}
	}
	updatedWithoutTenant(t, k, want)
	for id, tenant := range want {
		run, _, err := k.store.LoadRun(id)
		if err != nil || run.Tenant != tenant || columnOf(t, k, id) != tenant {
			t.Errorf("%s loads tenant %q (column %q, error %v), want %q", id, run.Tenant, columnOf(t, k, id), err, tenant)
		}
	}
	listsTenants(t, k, want)
}

// listsTenants lists every run with the tenant it was created under.
func listsTenants(t *testing.T, k kept, want map[string]string) {
	t.Helper()
	listed, err := k.store.Runs("")
	if err != nil || len(listed) != len(want) {
		t.Fatalf("listing gave %d runs, %v", len(listed), err)
	}
	for _, run := range listed {
		if run.Tenant != want[run.ID] {
			t.Errorf("the list gives %s tenant %q, want %q", run.ID, run.Tenant, want[run.ID])
		}
	}
}

// updatedWithoutTenant updates each run with its tenant left empty, which never moves it, and a missing run.
func updatedWithoutTenant(t *testing.T, k kept, runs map[string]string) {
	t.Helper()
	for id := range runs {
		run, _, err := k.store.LoadRun(id)
		if err != nil {
			t.Fatalf("loading %s: %v", id, err)
		}
		run.Tenant, run.Status = "", store.RunCompleted
		if err := k.store.UpdateRun(run); err != nil {
			t.Fatalf("updating %s: %v", id, err)
		}
	}
	if err := k.store.UpdateRun(runOf("run-missing", "")); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("updating a missing run gave %v, want not found", err)
	}
}

// @obligation AC-14
// TestRunsKeepTheirTenant creates a run without a tenant and one with tenant acme on the embedded file and on Postgres:
// the first is kept and loaded as the default tenant, the second as acme, and an update never moves either.
func TestRunsKeepTheirTenant(t *testing.T) {
	t.Run("embedded", func(t *testing.T) { keepsTenants(t, embeddedStore(t)) })
	t.Run("postgres", func(t *testing.T) { keepsTenants(t, postgresStore(t)) })
}
