package hooks_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/hooks/hookscheck"
)

// @obligation AC-35
// TestUndoRestoresThePreviousVersionAsANewVersion undoes an approved learned entry at version 3 on both stores, for
// memory and knowledge: version 4 holds the body of version 2, the entry version and the record version are both 4,
// and nothing is deleted (acceptance test 27).
func TestUndoRestoresThePreviousVersionAsANewVersion(t *testing.T) {
	bothStores(t, hookscheck.Undoes)
}

// @obligation AC-36
// TestUndoBoundaries refuses the undo of a first version with ErrFirstVersion, and holds the undo of an entry just
// undone to the version before that undo, never two steps back.
func TestUndoBoundaries(t *testing.T) {
	bothStores(t, hookscheck.Boundaries)
}
