package hooks_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/hooks/hookscheck"
)

// @obligation AC-37
// TestALostRaceLeavesNoUndoTarget puts a learned entry that loses its compare-and-set race, and one whose put fails,
// on the embedded store and on Postgres (the store of the Postgres driver packages): no kept version points at a body
// that was never live, and undo still restores a live one.
func TestALostRaceLeavesNoUndoTarget(t *testing.T) {
	bothStores(t, hookscheck.LostRace)
}
