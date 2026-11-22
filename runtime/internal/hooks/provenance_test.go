package hooks_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/hooks"
	"github.com/baori-ai/baori/runtime/internal/hooks/hookscheck"
	"github.com/baori-ai/baori/runtime/internal/memory"
)

// @obligation AC-34
// TestEveryWriteCarriesItsOrigin stores an agent's write, a console correction and a learned write on both stores and
// reads back origin run, origin person with writtenBy, and origin learned with lesson, evidence and approvedBy; the
// memory rules stamp an agent's write with the same words the hooks use.
func TestEveryWriteCarriesItsOrigin(t *testing.T) {
	if memory.OriginRun != string(hooks.OriginRun) || memory.StateApproved != hooks.StateApproved {
		t.Fatalf("the memory rules stamp %q %q, the hooks say %q %q", memory.OriginRun, memory.StateApproved,
			hooks.OriginRun, hooks.StateApproved)
	}
	bothStores(t, hookscheck.Stamps)
}
