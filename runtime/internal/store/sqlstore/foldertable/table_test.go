package foldertable_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/foldertable"
)

func TestARaiseNeverLowersTheDaysAndASetDoes(t *testing.T) {
	held, err := embedded.Open(t.Context(), filepath.Join(t.TempDir(), "run", "baori.db"))
	if err != nil {
		t.Fatal(err)
	}
	db, _, q := held.TableParts()
	table := foldertable.New(db, q)
	for _, step := range []struct {
		name string
		do   func() error
		want int
	}{
		{"nothing set", func() error { return nil }, 0},
		{"a raise from nothing", func() error { return table.Raise(t.Context(), 20) }, 20},
		{"a raise", func() error { return table.Raise(t.Context(), 30) }, 30},
		{"a raise to less", func() error { return table.Raise(t.Context(), 14) }, 30},
		{"a set to less", func() error { return table.Set(t.Context(), 14) }, 14},
	} {
		if err := step.do(); err != nil {
			t.Fatal(err)
		}
		if got, err := table.Load(t.Context()); err != nil || got != step.want {
			t.Fatalf("%s left %d days, %v, want %d", step.name, got, err, step.want)
		}
	}
	if err := held.Close(); err != nil {
		t.Fatal(err)
	}
	_, load := table.Load(t.Context())
	for _, err := range []error{load, table.Set(t.Context(), 14)} {
		if !errors.Is(err, foldertable.ErrUnreachable) {
			t.Errorf("a closed database gave %v", err)
		}
	}
}
