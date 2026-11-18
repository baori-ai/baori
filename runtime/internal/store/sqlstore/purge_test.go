package sqlstore_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
)

func TestAC14RepeatRecordsPastTheirWindowArePurgedByTheIndexedExpiry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "baori.db")
	s, err := embedded.Open(context.Background(), path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	now := time.Date(2026, 11, 17, 9, 0, 0, 0, time.UTC)
	for key, expires := range map[string]time.Time{
		"lapsed-claim": now.Add(-time.Second), "old-run": now.Add(-time.Hour), "live-run": now.Add(time.Hour),
	} {
		record := store.Repeat{Scope: "webhook:mollie\x00mollie", Key: key, Digest: "d", RunID: "r", Expires: expires}
		if err := s.SaveRepeat(record); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := s.Repeat("webhook:mollie\x00mollie", "live-run", now); err != nil {
		t.Fatal(err)
	}
	raw := rawOver(t, path)
	var left int
	if err := raw.QueryRowContext(t.Context(), `SELECT count(*) FROM repeats`).Scan(&left); err != nil || left != 1 {
		t.Fatalf("after the purge %d repeat records are left (%v), want the live one", left, err)
	}
	if plan := purgePlan(t, raw, now); !strings.Contains(plan, "repeats_expires") {
		t.Fatalf("the purge does not read the expiry index: %s", plan)
	}
}

// purgePlan is SQLite's query plan of the purge's read of expired records.
func purgePlan(t *testing.T, raw *sql.DB, now time.Time) string {
	t.Helper()
	rows, err := raw.QueryContext(t.Context(),
		`EXPLAIN QUERY PLAN SELECT ord FROM repeats WHERE expires <= ? ORDER BY expires LIMIT ?`, now.UnixNano(), 100)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	plan := []string{}
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, detail)
	}
	return strings.Join(plan, " ")
}
