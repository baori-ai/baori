package stoptable_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/controls/capacity"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/stoptable"
)

func opened(t *testing.T) (*stoptable.Table, func() error) {
	t.Helper()
	held, err := embedded.Open(context.Background(), filepath.Join(t.TempDir(), "run", "baori.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = held.Close() })
	db, _, q := held.TableParts()
	return stoptable.New(db, q), held.Close
}

//nolint:gocyclo // one scenario, read top to bottom
func TestTheNoteOfAStopIsKeptMarkedAndCleared(t *testing.T) {
	table, _ := opened(t)
	ctx := t.Context()
	if err := table.Mark(ctx, capacity.Lowered, 18); err != nil {
		t.Fatal(err)
	}
	if _, found, err := table.Load(ctx); found || err != nil {
		t.Fatalf("marking no note made one: %v", err)
	}
	for _, want := range []capacity.Note{
		{Earlier: 40, Known: true, State: capacity.NotLowered}, {Earlier: capacity.Uncapped, Known: true}, {},
	} {
		if err := table.Keep(ctx, want); err != nil {
			t.Fatal(err)
		}
		if got, found, err := table.Load(ctx); got != want || !found || err != nil {
			t.Fatalf("the note reads %+v %t %v, want %+v", got, found, err, want)
		}
	}
	if err := table.Mark(ctx, capacity.Lowered, 18); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := table.Load(ctx); got.State != capacity.Lowered || got.Lanes != 18 {
		t.Fatalf("the marked note reads %+v", got)
	}
	if err := table.Clear(ctx); err != nil {
		t.Fatal(err)
	}
	if _, found, err := table.Load(ctx); found || err != nil {
		t.Fatalf("a cleared note is still there: %v", err)
	}
}

func TestADatabaseThatIsGoneIsNamed(t *testing.T) {
	made, end := opened(t)
	if err := made.Clear(t.Context()); err != nil {
		t.Fatal(err)
	}
	fresh, endFresh := opened(t)
	if err := errors.Join(end(), endFresh()); err != nil {
		t.Fatal(err)
	}
	for _, table := range []*stoptable.Table{made, fresh} {
		_, _, load := table.Load(t.Context())
		for _, err := range []error{load, table.Clear(t.Context())} {
			if !errors.Is(err, stoptable.ErrUnreachable) {
				t.Errorf("a closed database gave %v", err)
			}
		}
	}
}
