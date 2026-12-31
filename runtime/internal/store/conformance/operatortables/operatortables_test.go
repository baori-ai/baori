package operatortables_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store/conformance/operatortables"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
)

func opened(t *testing.T) *embedded.Store {
	t.Helper()
	held, err := embedded.Open(t.Context(), filepath.Join(t.TempDir(), "run", "baori.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = held.Close() })
	return held
}

func closed(t *testing.T) *embedded.Store {
	t.Helper()
	held := opened(t)
	if err := held.Close(); err != nil {
		t.Fatal(err)
	}
	return held
}

func TestTheOperatorTablesOnTheFileStore(t *testing.T) {
	held := opened(t)
	operatortables.Run(t, held, held)
}

func TestEachCheckFindsAGuardThatReadsAnotherDatabaseOrNone(t *testing.T) {
	for name, check := range map[string]func(context.Context, operatortables.Store, operatortables.Store) error{
		"the folder days": operatortables.Folders, "the kept releases": operatortables.Kept,
		"the pulled releases": operatortables.Pulled,
	} {
		t.Run(name, func(t *testing.T) {
			if err := check(t.Context(), opened(t), opened(t)); !errors.Is(err, operatortables.ErrWrong) {
				t.Errorf("two databases gave %v", err)
			}
			for _, err := range []error{
				check(t.Context(), closed(t), opened(t)), check(t.Context(), opened(t), closed(t)),
			} {
				if err == nil || errors.Is(err, operatortables.ErrWrong) {
					t.Errorf("a closed database gave %v, want its own fault", err)
				}
			}
		})
	}
}
