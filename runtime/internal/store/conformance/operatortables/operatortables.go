// Package operatortables is the shared check of the tables a guard makes at their first use, outside the numbered
// schema versions: the days run folders are kept, the releases a person keeps and the releases a person pulled.
package operatortables

import (
	"context"
	"database/sql"
	"slices"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/foldertable"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/keeptable"
)

// Store is a store that shares its database, as each SQL store does.
type Store interface {
	TableParts() (*sql.DB, func(context.Context, bool, func(*sql.Tx) error) error, func(string) string)
}

// Run checks the tables on one handle and reads what it wrote back on a second, as another guard would.
func Run(t *testing.T, first, second Store) {
	t.Helper()
	db, _, q := first.TableParts()
	other, _, otherQ := second.TableParts()
	t.Run("AC-99 a raise of the folder days never lowers them and a set does", func(t *testing.T) {
		folders(t, foldertable.New(db, q), foldertable.New(other, otherQ))
	})
	t.Run("AC-103 a kept release stays while it is needed", func(t *testing.T) {
		kept(t, keeptable.New(db, q), keeptable.New(other, otherQ))
	})
	t.Run("AC-106 a pulled release stays pulled", func(t *testing.T) {
		pulled(t, keeptable.New(db, q), keeptable.New(other, otherQ))
	})
}

func folders(t *testing.T, first, second *foldertable.Table) {
	t.Helper()
	ctx := t.Context()
	for _, step := range []struct {
		name string
		do   func() error
		want int
	}{
		{"nothing set", func() error { return nil }, 0},
		{"a raise from nothing", func() error { return first.Raise(ctx, 20) }, 20},
		{"a raise on the second handle", func() error { return second.Raise(ctx, 30) }, 30},
		{"a raise to less", func() error { return first.Raise(ctx, 14) }, 30},
		{"a set to less", func() error { return first.Set(ctx, 14) }, 14},
	} {
		if err := step.do(); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		if got, err := second.Load(ctx); err != nil || got != step.want {
			t.Fatalf("%s left %d days, %v, want %d", step.name, got, err, step.want)
		}
	}
}

func kept(t *testing.T, first, second *keeptable.Table) {
	t.Helper()
	for _, step := range []struct {
		digest       string
		needed, want []string
	}{
		{"a", []string{"a"}, []string{"a"}},
		{"a", []string{"a"}, []string{"a"}},
		{"b", []string{"a", "b"}, []string{"a", "b"}},
		{"c", []string{"b", "c"}, []string{"b", "c"}},
	} {
		if err := first.Keep(t.Context(), by(step.digest), step.needed); err != nil {
			t.Fatal(err)
		}
		if got, err := second.Load(t.Context()); err != nil || !slices.Equal(got, step.want) {
			t.Fatalf("keeping %s left %v, %v, want %v", step.digest, got, err, step.want)
		}
	}
}

func pulled(t *testing.T, first, second *keeptable.Table) {
	t.Helper()
	if held, err := second.Pulled(t.Context(), "a"); err != nil || held {
		t.Fatalf("before the pull the release reads %v, %v", held, err)
	}
	for _, again := range []bool{false, true} {
		if before, err := first.Pull(t.Context(), by("a")); err != nil || before != again {
			t.Fatalf("the pull said %v, %v, want %v", before, err, again)
		}
	}
	if held, err := second.Pulled(t.Context(), "a"); err != nil || !held {
		t.Fatalf("after the pull the release reads %v, %v", held, err)
	}
}

func by(digest string) keeptable.Keep {
	return keeptable.Keep{Digest: digest, Who: "sara", At: time.Now()}
}
