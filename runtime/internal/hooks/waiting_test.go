package hooks_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/hooks/hookscheck"
)

// @obligation AC-30
// TestAWaitingEntryIsUnreadableOnEveryReadPath stores a waiting memory entry and a waiting knowledge entry on the
// embedded store and on Postgres, and finds neither in any answer of memory recall, get or list, knowledge words or
// meaning search, rank, subject:show or a built-in tool (acceptance test 27).
func TestAWaitingEntryIsUnreadableOnEveryReadPath(t *testing.T) {
	bothStores(t, hookscheck.HidesWaiting)
}
