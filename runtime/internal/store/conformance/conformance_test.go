package conformance

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/consoletable"
)

func opened(t *testing.T, path string) *embedded.Store {
	t.Helper()
	s, err := embedded.Open(context.Background(), path)
	if err != nil {
		t.Fatalf("opening the store: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// AC-36: the store suite runs on a store that keeps nothing.
func TestAC36TheStoreSuiteRunsOnAStoreThatKeepsNothing(t *testing.T) {
	Store(t, Harness{Fresh: func(*testing.T) store.Store { return memory.New() }})
}

func TestAC62TheSignInSuiteRunsOnAStoreThatKeepsNothing(t *testing.T) {
	SignIns(t, SignInHarness{Fresh: func(*testing.T) store.SignIns { return memory.New() }})
}

// onFile keeps a shared SQL store on one sqlite file, with no file lock, so a restart, a crash and a second guard each
// open another handle on the same file.
type onFile struct {
	t     *testing.T
	paths map[store.Store]string
}

func (f onFile) handle(path string) store.Store {
	f.t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)")
	if err != nil {
		f.t.Fatalf("opening the file: %v", err)
	}
	db.SetMaxOpenConns(1)
	s, err := sqlstore.New(context.Background(), db, "file", sqlstore.Dialect{
		Field: embedded.Field,
		Steps: [][]string{{}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}},
	})
	if err != nil {
		f.t.Fatalf("opening the store: %v", err)
	}
	f.t.Cleanup(func() { _ = db.Close() })
	console := consoletable.New(consoletable.Dialect{DB: db, Q: func(q string) string { return q }})
	made := &fileStore{Store: s, Table: console}
	f.paths[made] = path
	return made
}

// fileStore is the shared SQL store beside the console store over one file handle, so it satisfies store.Store in the
// conformance harness as the embedded and Postgres stores do.
type fileStore struct {
	*sqlstore.Store
	*consoletable.Table
}

func (f onFile) fresh(t *testing.T) store.Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "baori.db")
	made, err := embedded.Open(context.Background(), path)
	if err != nil {
		t.Fatalf("making the file: %v", err)
	}
	_ = made.Close()
	return f.handle(path)
}

// AC-36: the store suite runs on a store that keeps its file.
func TestAC36TheStoreSuiteRunsOnAStoreThatKeepsItsFile(t *testing.T) {
	f := onFile{t: t, paths: map[store.Store]string{}}
	Store(t, Harness{
		Fresh: f.fresh,
		Reopen: func(_ *testing.T, s store.Store) store.Store {
			_ = s.Close()
			return f.handle(f.paths[s])
		},
		Crash:  func(_ *testing.T, s store.Store) store.Store { return f.handle(f.paths[s]) },
		Second: func(_ *testing.T, s store.Store) store.Store { return f.handle(f.paths[s]) },
	})
}

// AC-36: the retention scan runs on a durable records driver.
func TestAC36TheRetentionScanRunsOnADurableRecordsDriver(t *testing.T) {
	held := map[wire.Driver]*embedded.Store{}
	open := func(path string) wire.Driver {
		s := opened(t, path)
		d := s.Memory(embedded.Name)
		held[d] = s
		return d
	}
	Retention(t, func() wire.Driver { return open(filepath.Join(t.TempDir(), "baori.db")) },
		func(d wire.Driver) wire.Driver {
			s := held[d]
			_ = s.Close()
			return open(s.Path())
		})
}

// AC-36: a Postgres check is skipped when no server is named.
func TestAC36APostgresCheckIsSkippedWhenNoServerIsNamed(t *testing.T) {
	t.Setenv(PostgresEnv, "")
	skipped := t.Run("no server", func(t *testing.T) { PostgresURL(t) })
	if !skipped {
		t.Fatalf("a missing server failed the check")
	}
	t.Setenv(PostgresEnv, "postgres://127.0.0.1:1/shop")
	if got := PostgresURL(t); got != "postgres://127.0.0.1:1/shop" {
		t.Fatalf("the named server came back as %q", got)
	}
	t.Run("server not as needed", func(t *testing.T) {
		SkipUnless(t, true, keptSeal)
		SkipUnless(t, false, "the server has no vector extension")
		t.Fatalf("a check whose server is not as needed ran on")
	})
}
