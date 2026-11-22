package hooks_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/hooks/hookscheck"
)

// @obligation AC-41
// TestApproveMakesAWaitingEntryReadable approves a waiting learned memory entry and a waiting learned knowledge entry
// on both stores: each gets a new approved version naming its approver and becomes readable, and approving it again
// is a conflict.
func TestApproveMakesAWaitingEntryReadable(t *testing.T) {
	bothStores(t, hookscheck.Approves)
}
