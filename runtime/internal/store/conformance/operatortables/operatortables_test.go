package operatortables_test

import (
	"path/filepath"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store/conformance/operatortables"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
)

func TestTheOperatorTablesOnTheFileStore(t *testing.T) {
	held, err := embedded.Open(t.Context(), filepath.Join(t.TempDir(), "run", "baori.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = held.Close() })
	operatortables.Run(t, held, held)
}
