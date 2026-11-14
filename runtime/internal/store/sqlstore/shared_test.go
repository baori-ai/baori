package sqlstore_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/conformance"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
)

func rawOver(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatalf("raw: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func hexScoped(t *testing.T) *sqlstore.Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "baori.db")
	made, err := embedded.Open(context.Background(), path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	_ = made.Close()
	s, err := sqlstore.New(context.Background(), rawOver(t, path), "hex", sqlstore.Dialect{
		Steps: [][]string{{}, {}, {}}, HexScopes: true,
	})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	return s
}

func TestTD01M75WA8BMARepeatScopeWithANULIsKeptAsHexWhereTextRefusesIt(t *testing.T) {
	conformance.Store(t, conformance.Harness{Fresh: func(t *testing.T) store.Store {
		t.Helper()
		return hexScoped(t)
	}})
}

func TestTD01M75WA8BMEveryRepeatClaimOnAClosedStoreFails(t *testing.T) {
	s := closed(t)
	at := time.Now()
	calls := map[string]error{"forget": s.ForgetRepeat("s", "k")}
	_, _, calls["claim"] = s.ClaimRepeat(store.Repeat{Scope: "s", Key: "k"}, at)
	for name, err := range calls {
		if err == nil {
			t.Errorf("%s on a closed store gave no error", name)
		}
	}
}
