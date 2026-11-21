package linktable_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/mailconfirm"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/linktable"

	_ "modernc.org/sqlite"
)

var noon = time.Date(2026, 11, 21, 12, 0, 0, 0, time.UTC) //nolint:gochecknoglobals // one fixed instant

var _ mailconfirm.Spent = (*linktable.Table)(nil)

func same(q string) string { return q }

func open(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(10000)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func replica(t *testing.T, path string, now *time.Time) *linktable.Table {
	t.Helper()
	return linktable.New(linktable.Dialect{DB: open(t, path), Q: same, Now: func() time.Time { return *now }})
}

// @obligation AC-87
func TestUsedLinksAreDurableAcrossReplicasAndSpendOnce(t *testing.T) {
	ctx := context.Background()
	path, now := filepath.Join(t.TempDir(), "run.db"), noon
	replicas := []*linktable.Table{replica(t, path, &now), replica(t, path, &now)}
	if used, err := replicas[1].Used(ctx, "link-1"); err != nil || used {
		t.Fatalf("a fresh link reads used=%v, %v", used, err)
	}
	var won atomic.Int32
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func(table *linktable.Table) {
			defer wg.Done()
			if first, err := table.Spend(ctx, "link-1", noon.Add(time.Hour)); err == nil && first {
				won.Add(1)
			}
		}(replicas[i%2])
	}
	wg.Wait()
	if won.Load() != 1 {
		t.Fatalf("%d submits won across two replicas, want exactly one", won.Load())
	}
	if used, err := replicas[0].Used(ctx, "link-1"); err != nil || !used {
		t.Fatalf("the spent link reads used=%v, %v on the other replica", used, err)
	}
}

func TestOldLinksArePurgedAnHourPastExpiry(t *testing.T) {
	ctx := context.Background()
	now := noon
	table := replica(t, filepath.Join(t.TempDir(), "run.db"), &now)
	if first, err := table.Spend(ctx, "old", noon); err != nil || !first {
		t.Fatalf("first spend %v, %v", first, err)
	}
	now = noon.Add(2 * time.Hour)
	if first, err := table.Spend(ctx, "new", now.Add(time.Hour)); err != nil || !first {
		t.Fatalf("second spend %v, %v", first, err)
	}
	if used, err := table.Used(ctx, "old"); err != nil || used {
		t.Fatalf("a link two hours past expiry reads used=%v, %v", used, err)
	}
}

func TestStoreFaultsAreErrors(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "run.db")
	closed := open(t, path)
	_ = closed.Close()
	broken := linktable.New(linktable.Dialect{DB: closed, Q: same})
	if _, err := broken.Spend(ctx, "a", noon); err == nil {
		t.Fatal("a closed database spent a link")
	}
	if _, err := broken.Used(ctx, "a"); err == nil {
		t.Fatal("a closed database read a link")
	}
	for _, word := range []string{"DELETE", "INSERT", "SELECT"} {
		bad := func(q string) string { return strings.Replace(q, word, "NOPE", 1) }
		table := linktable.New(linktable.Dialect{DB: open(t, path), Q: bad, Nanos: "BIGINT"})
		_, spendErr := table.Spend(ctx, "b", noon)
		_, usedErr := table.Used(ctx, "b")
		if spendErr == nil && usedErr == nil {
			t.Fatalf("a broken %s statement answered no error", word)
		}
	}
	if got := linktable.Down(); len(got) != 1 || !strings.Contains(got[0], "mail_links_used") {
		t.Fatalf("down is %v", got)
	}
}
