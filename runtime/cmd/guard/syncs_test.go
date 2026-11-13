package main

import (
	"context"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

const pinnedModel = "x:m"

const shopName = "shop"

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
	meaning := &knowledgestep.Meaning{Models: map[string]models.Embedding{pinnedModel: model}}
	if _, ok := pinnedOf(meaning, &plan.Step{Embedding: pinnedModel}); !ok {
		t.Fatalf("the pinned model was not found")
	}
	if _, ok := pinnedOf(nil, &plan.Step{Embedding: pinnedModel}); ok {
		t.Fatalf("a guard with no meaning found a pinned model")
	}
	if syncsOf(serving{}, nil, engineParts{}, nil) != nil {
		t.Fatalf("a guard with no knowledge store serves syncs")
	}
}

func TestFR9ALiveGuardReadsAConnectionSourceThroughItsPackageAndAFolderFromTheProject(t *testing.T) {
	table := &connections.Table{Format: 1, Connections: map[string]connections.Connection{
		"drive":  {Driver: "google-drive", Source: &connections.Source{Server: "https://files.example"}},
		shopName: {Driver: engine.ModeFakes},
	}}
	if sourcesOf(serving{options: serveOptions{mode: engine.ModeFakes}}, table, nil) != nil {
		t.Fatal("a fakes guard reads no connection source live")
	}
	live := sourcesOf(serving{options: serveOptions{mode: engine.ModeLive}}, table, nil)
	set := &plan.Step{Set: "policies", Sources: []plan.KnowledgeSource{
		{Kind: plan.SourceFolder, Location: "knowledge/policies"},
		{Kind: plan.SourceConnection, Connection: "drive", Location: "Policies"},
		{Kind: plan.SourceConnection, Connection: shopName, Location: "Notes"},
	}}
	readers := live.readers(set)
	if len(readers) != 2 || readers[0].Name() != "knowledge/policies" || readers[1].Name() != "Policies" {
		t.Fatalf("want the folder and the drive source, got %d readers", len(readers))
	}
	if _, ok := readers[1].(knowledge.Connection); !ok {
		t.Fatal("the drive source is not read through its package")
	}
}
