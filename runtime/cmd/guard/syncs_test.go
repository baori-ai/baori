package main

import (
	"context"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

type sizedEmbedder struct {
	size    int
	outcome string
}

func (e sizedEmbedder) Embed(_ context.Context, req models.EmbedRequest) models.Embedded {
	vectors := make([][]float64, len(req.Texts))
	for i := range vectors {
		vectors[i] = make([]float64, e.size)
	}
	return models.Embedded{Outcome: e.outcome, Vectors: vectors, TokensIn: 4, Reason: "it failed"}
}

func TestAC33AC45TheGuardEmbedsASyncsPassagesAndRefusesAVectorOfTheWrongSize(t *testing.T) {
	model := models.Embedding{Model: "m", Dimensions: 2, Price: models.Price{In: 1, Currency: "USD"}}
	cases := map[string]struct {
		embedder sizedEmbedder
		fails    bool
	}{
		"answered":   {sizedEmbedder{2, models.OutcomeAnswered}, false},
		"wrong size": {sizedEmbedder{3, models.OutcomeAnswered}, true},
		"failed":     {sizedEmbedder{2, models.OutcomeTransient}, true},
	}
	for name, tc := range cases {
		vectors, cost, err := embedderOf(tc.embedder, model)(context.Background(), []string{"a", "b"})
		if (err != nil) != tc.fails || cost == nil || (!tc.fails && len(vectors) != 2) {
			t.Fatalf("%s: vectors %d, cost %v, err %v", name, len(vectors), cost, err)
		}
	}
	meaning := &knowledgestep.Meaning{Models: map[string]models.Embedding{"x:m": model}}
	if _, ok := pinnedOf(meaning, &plan.Step{Embedding: "x:m"}); !ok {
		t.Fatalf("the pinned model was not found")
	}
	if _, ok := pinnedOf(nil, &plan.Step{Embedding: "x:m"}); ok {
		t.Fatalf("a guard with no meaning found a pinned model")
	}
	if syncsOf(serving{}, nil, engineParts{}) != nil {
		t.Fatalf("a guard with no knowledge store serves syncs")
	}
}
