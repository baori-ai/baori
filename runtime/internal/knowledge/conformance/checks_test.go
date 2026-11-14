package conformance

import (
	"context"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/suite"
)

// eager answers every search with the refund passages, each saying the words asked.
type eager struct{ wire.Driver }

func (e eager) SearchWords(ctx context.Context, search wire.Search) ([]wire.Passage, error) {
	asked := search.Words
	search.Words = "refund"
	found, err := e.Driver.SearchWords(ctx, search)
	for i := range found {
		found[i].Text = asked
	}
	return found, err
}

// forgetful says it deleted a document and keeps it.
type forgetful struct{ wire.Driver }

func (forgetful) DeleteDocument(context.Context, wire.Scope, string) (int, error) {
	return 1, nil
}

// blank finds nothing.
type blank struct{ wire.Driver }

func (blank) SearchWords(context.Context, wire.Search) ([]wire.Passage, error) {
	return nil, nil
}

func namedBy(t *testing.T, f func(suite.T)) {
	t.Helper()
	if named := suite.Record(t, f); len(named) == 0 {
		t.Error("the check passed")
	}
}

func TestAC36AGuardCheckNamesADriverThatFindsTooMuchOrForgets(t *testing.T) {
	namedBy(t, func(t suite.T) { nothingFits(t, storeOf(eager{fake.New()}, folderOf())) })
	namedBy(t, func(t suite.T) { deletedAtSource(t, forgetful{fake.New()}) })
	made := 0
	namedBy(t, func(t suite.T) {
		shapedByModel(t, func() wire.Driver {
			made++
			if made > 1 {
				return blank{fake.New()}
			}
			return fake.New()
		})
	})
}

func TestAC36TheShapingCheckNamesAnAnswerThatIsNotShapedOrSaysTooMuch(t *testing.T) {
	shaped := knowledgestep.Shaped{
		Shaped: true, Untrusted: true, Text: shapedText, Sources: []knowledgestep.ShapedSource{{}},
	}
	for _, outcome := range []knowledgestep.Outcome{
		{},
		{Output: []any{knowledgestep.Shaped{}}},
		{Output: []any{shaped}, Chosen: []any{"one"}},
	} {
		namedBy(t, func(t suite.T) { shapedInBudget(t, outcome) })
	}
}
