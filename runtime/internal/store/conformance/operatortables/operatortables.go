// Package operatortables is the shared check of the tables a guard makes at their first use, outside the numbered
// schema versions: the days run folders are kept, the releases a person keeps and the releases a person pulled.
package operatortables

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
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

// ErrWrong says a table answered, and not what was written to it.
var ErrWrong = errors.New("the table does not hold what was written")

// Run checks the tables on one handle and reads what it wrote back on a second, as another guard would.
func Run(t *testing.T, first, second Store) {
	t.Helper()
	for _, one := range []struct {
		name string
		do   func(ctx context.Context, first, second Store) error
	}{
		{"AC-99 a raise of the folder days never lowers them and a set does", Folders},
		{"AC-103 a kept release stays while it is needed", Kept},
		{"AC-106 a pulled release stays pulled", Pulled},
	} {
		t.Run(one.name, func(t *testing.T) {
			if err := one.do(t.Context(), first, second); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func foldersOf(s Store) *foldertable.Table {
	db, _, q := s.TableParts()
	return foldertable.New(db, q)
}

func releasesOf(s Store) *keeptable.Table {
	db, _, q := s.TableParts()
	return keeptable.New(db, q)
}

// Folders gives what is wrong with the days run folders are kept: a raise never lowers them and a set does.
func Folders(ctx context.Context, first, second Store) error {
	writer, reader := foldersOf(first), foldersOf(second)
	for _, step := range []struct {
		name string
		do   func() error
		want int
	}{
		{"nothing set", func() error { return nil }, 0},
		{"a raise from nothing", func() error { return writer.Raise(ctx, 20) }, 20},
		{"a raise on the second handle", func() error { return reader.Raise(ctx, 30) }, 30},
		{"a raise to less", func() error { return writer.Raise(ctx, 14) }, 30},
		{"a set to less", func() error { return writer.Set(ctx, 14) }, 14},
	} {
		if err := step.do(); err != nil {
			return fmt.Errorf("%s: %w", step.name, err)
		}
		if got, err := reader.Load(ctx); err != nil || got != step.want {
			return fmt.Errorf("%s left %d days, want %d (%w)", step.name, got, step.want, cmp.Or(err, ErrWrong))
		}
	}
	return nil
}

// Kept gives what is wrong with the releases a person keeps: each stays while it is needed and goes with the need.
func Kept(ctx context.Context, first, second Store) error {
	writer, reader := releasesOf(first), releasesOf(second)
	for _, step := range []struct {
		digest       string
		needed, want []string
	}{
		{"a", []string{"a"}, []string{"a"}},
		{"a", []string{"a"}, []string{"a"}},
		{"b", []string{"a", "b"}, []string{"a", "b"}},
		{"c", []string{"b", "c"}, []string{"b", "c"}},
	} {
		if err := writer.Keep(ctx, by(step.digest), step.needed); err != nil {
			return fmt.Errorf("keeping %s: %w", step.digest, err)
		}
		if got, err := reader.Load(ctx); err != nil || !slices.Equal(got, step.want) {
			return fmt.Errorf("keeping %s left %v, want %v (%w)", step.digest, got, step.want, cmp.Or(err, ErrWrong))
		}
	}
	return nil
}

// Pulled gives what is wrong with the releases a person pulled: a second pull is told of the first, and both guards
// read it.
func Pulled(ctx context.Context, first, second Store) error {
	writer, reader := releasesOf(first), releasesOf(second)
	if held, err := reader.Pulled(ctx, "a"); err != nil || held {
		return fmt.Errorf("before the pull the release reads %v (%w)", held, cmp.Or(err, ErrWrong))
	}
	for _, again := range []bool{false, true} {
		if before, err := writer.Pull(ctx, by("a")); err != nil || before != again {
			return fmt.Errorf("the pull said %v, want %v (%w)", before, again, cmp.Or(err, ErrWrong))
		}
	}
	if held, err := reader.Pulled(ctx, "a"); err != nil || !held {
		return fmt.Errorf("after the pull the release reads %v (%w)", held, cmp.Or(err, ErrWrong))
	}
	return nil
}

func by(digest string) keeptable.Keep {
	return keeptable.Keep{Digest: digest, Who: "sara", At: time.Now()}
}
