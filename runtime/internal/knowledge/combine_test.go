package knowledge_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
)

func scored(address string, score float64) wire.Passage {
	return wire.Passage{Document: "d.md", Address: address, Score: &score}
}

func TestAC9WordsAndMeaningCombineByRankAndAFarPassageIsDropped(t *testing.T) {
	combined := knowledge.Combine(
		[]wire.Passage{scored("Delivery", 1), scored("Returns", 0.5)},
		[]wire.Passage{scored("Returns", 0.9), scored("Refunds", 0.8), scored("Opening hours", 0.1)},
	)
	got := []string{}
	for _, passage := range combined {
		got = append(got, passage.Address)
	}
	want := []string{"Returns", "Delivery", "Refunds"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Fatalf("combined %v, want %v", got, want)
	}
	if len(knowledge.Combine(nil, []wire.Passage{{Document: "d", Address: "unscored"}})) != 1 {
		t.Fatalf("a passage with no score was dropped")
	}
}
