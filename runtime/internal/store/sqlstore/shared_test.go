package sqlstore_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/conformance"
	"github.com/baori-ai/baori/runtime/internal/store/conformance/claims"
	"github.com/baori-ai/baori/runtime/internal/store/conformance/controls"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/consoletable"
)

// shared is the bare shared SQL store beside the console store over the same handle, so it satisfies store.Store in
// the conformance harness as the embedded and Postgres stores do.
type shared struct {
	*sqlstore.Store
	*consoletable.Table
}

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

func hexScoped(t *testing.T) *shared {
	t.Helper()
	path := filepath.Join(t.TempDir(), "baori.db")
	made, err := embedded.Open(context.Background(), path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	_ = made.Close()
	db := rawOver(t, path)
	s, err := sqlstore.New(context.Background(), db, "hex", sqlstore.Dialect{
		Field: embedded.Field,
		Steps: [][]string{{}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}}, HexScopes: true,
	})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	return &shared{Store: s, Table: consoletable.New(consoletable.Dialect{DB: db, Q: func(q string) string { return q }})}
}

func TestTD01M75WA8BMARepeatScopeWithANULIsKeptAsHexWhereTextRefusesIt(t *testing.T) {
	conformance.Store(t, conformance.Harness{Fresh: func(t *testing.T) store.Store {
		t.Helper()
		return hexScoped(t)
	}})
}

func TestTD01M75WA8BMEveryRepeatClaimAndBucketCallOnAClosedStoreFails(t *testing.T) {
	s := closed(t)
	at := time.Now()
	calls := map[string]error{"forget": s.ForgetRepeat("s", "k", at), "down": s.StepDown(context.Background())}
	_, calls["settle"] = s.SettleRepeat(store.Repeat{Scope: "s", Key: "k"}, at)
	_, _, calls["claim"] = s.ClaimRepeat(store.Repeat{Scope: "s", Key: "k"}, at)
	_, calls["take"] = s.TakeToken(store.Take{ID: "b", Burst: 1, Now: at, Spend: true})
	_, calls["check"] = s.TakeToken(store.Take{ID: "b", Burst: 1, Now: at})
	for name, err := range calls {
		if err == nil {
			t.Errorf("%s on a closed store gave no error", name)
		}
	}
}

func TestTD01M75WA8Y1Ac31AStoreStepsDownFromVersionFourOnlyAndDropsTheBuckets(t *testing.T) {
	ctx := context.Background()
	s := hexScoped(t)
	take := store.Take{ID: "k", Interval: time.Minute, Burst: 1, Now: time.Now(), Spend: true}
	if _, err := s.TakeToken(take); err != nil {
		t.Fatal(err)
	}
	for range s.Current() - 3 {
		if err := s.StepDown(ctx); err != nil {
			t.Fatalf("stepping down: %v", err)
		}
	}
	if found, _ := s.Version(ctx); found != 3 {
		t.Fatalf("the store is at %d, want 3", found)
	}
	if _, err := s.TakeToken(take); err == nil {
		t.Error("the buckets table outlived the step down")
	}
	if err := s.StepDown(ctx); err == nil || !strings.Contains(err.Error(), "has no way down") {
		t.Errorf("a step down from version 3 gave %v", err)
	}
}

func TestAC121ClaimsConformanceOnTheSharedSQLStore(t *testing.T) {
	claims.Run(t, claims.Harness{Fresh: func(t *testing.T) store.Store {
		t.Helper()
		return hexScoped(t)
	}})
}

// AC-26 AC-27: the shared SQL store keeps the control state, its records and a held run's approvals as every store.
func TestAC26ControlsConformanceOnTheSharedSQLStore(t *testing.T) {
	controls.Run(t, controls.Harness{Fresh: func(t *testing.T) store.Store {
		t.Helper()
		return hexScoped(t)
	}})
}
