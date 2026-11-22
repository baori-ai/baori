package hookscheck_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/hooks/hookscheck"
	"github.com/baori-ai/baori/runtime/internal/hooks/hookstest"
	knowledgefake "github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	memoryfake "github.com/baori-ai/baori/runtime/internal/memory/fake"
)

func fakes() hookscheck.Harness {
	return hookscheck.Harness{Fresh: func(*testing.T) hookscheck.Stores {
		return hookscheck.Stores{Memory: memoryfake.New(), Knowledge: knowledgefake.New(), Versions: hookstest.NewVersions()}
	}}
}

// @obligation AC-30
// @obligation AC-34
// @obligation AC-35
// @obligation AC-36
// @obligation AC-37
// @obligation AC-41
// TestTheHooksChecksHoldOverTheFakes runs every check of the hooks layer over the fake drivers of fakes mode and the
// in-memory versions.
func TestTheHooksChecksHoldOverTheFakes(t *testing.T) {
	h := fakes()
	t.Run("waiting", func(t *testing.T) { hookscheck.HidesWaiting(t, h) })
	t.Run("stamps", func(t *testing.T) { hookscheck.Stamps(t, h) })
	t.Run("undoes", func(t *testing.T) { hookscheck.Undoes(t, h) })
	t.Run("boundaries", func(t *testing.T) { hookscheck.Boundaries(t, h) })
	t.Run("approves", func(t *testing.T) { hookscheck.Approves(t, h) })
	t.Run("lost race", func(t *testing.T) { hookscheck.LostRace(t, h) })
}

// TestADocumentOfAMeaningStoreCarriesItsVectors holds the vectors the checks store beside a passage for a store that
// searches by meaning.
func TestADocumentOfAMeaningStoreCarriesItsVectors(t *testing.T) {
	doc := hookscheck.Document("d", "text", true)
	if len(doc.Vectors) != 1 || doc.Model != hookscheck.Model || hookscheck.Meaning(knowledgefake.New()) {
		t.Errorf("the document %+v", doc)
	}
}
