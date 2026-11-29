package main

import (
	"context"
	"os"
	"reflect"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/atsource"
	knowledgefake "github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/server"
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
		driveName: {Driver: "google-drive", Source: &connections.Source{Server: "https://files.example"}},
		shopName:  {Driver: engine.ModeFakes},
	}}
	if sourcesOf(serving{options: serveOptions{mode: engine.ModeFakes}}, table, nil) != nil {
		t.Fatal("a fakes guard reads no connection source live")
	}
	live := sourcesOf(serving{options: serveOptions{mode: engine.ModeLive}}, table, nil)
	set := &plan.Step{Set: "policies", Sources: []plan.KnowledgeSource{
		{Kind: plan.SourceFolder, Location: "knowledge/policies"},
		{Kind: plan.SourceConnection, Connection: driveName, Location: "Policies"},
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

func TestAC33TheSyncServiceFindsALoadedSetAndPricesAndEmbedsOnlyItsPinnedModel(t *testing.T) {
	plans := server.NewPlans(os.DirFS(plansDir(t)), func(*plan.Plan) error { return nil })
	if err := plans.Reload(); err != nil {
		t.Fatalf("loading the plans: %v", err)
	}
	model := models.Embedding{Model: "m", Dimensions: 2, Connection: shopName, Price: models.Price{In: 1, Currency: "USD"}}
	known := &knowledgestep.Store{Driver: knowledgefake.New(), Meaning: &knowledgestep.Meaning{
		Models:    map[string]models.Embedding{pinnedModel: model},
		Embedders: map[string]models.Embedder{shopName: sizedEmbedder{2, models.OutcomeAnswered}},
	}}
	service := syncsOf(serving{clock: fixedClock{}}, plans, engineParts{knowledge: known}, nil)
	set, found := service.Sets("policies")
	_, other := service.Sets("nothing")
	if !found || other || set.Set != "policies" || service.Now == nil {
		t.Fatalf("the sets found are wrong: %v, %v", set, other)
	}
	pinned, unpinned := &plan.Step{Embedding: pinnedModel}, &plan.Step{}
	given := []bool{
		service.Pricing(pinned) != nil, service.Pricing(unpinned) != nil,
		service.Embed(pinned) != nil, service.Embed(unpinned) != nil,
	}
	delete(known.Meaning.Embedders, shopName)
	given = append(given, service.Embed(pinned) != nil)
	if !reflect.DeepEqual(given, []bool{true, false, true, false, false}) {
		t.Fatalf("pricing and embedders given for the pinned model only, with a connection that embeds: %v", given)
	}
}

func TestAC34ALiveGuardAsksASetAtItsSourcesThroughThePackages(t *testing.T) {
	table := &connections.Table{Format: 1, Connections: map[string]connections.Connection{
		driveName: {Driver: "google-drive", Source: &connections.Source{Server: "https://files.example"}},
	}}
	live := sourcesOf(serving{options: serveOptions{mode: engine.ModeLive}}, table, nil)
	known := &knowledgestep.Store{Driver: knowledgefake.New()}
	if syncsOf(serving{}, nil, engineParts{knowledge: known}, live) == nil || live.driver == nil {
		t.Fatal("the live sources were not given the store")
	}
	if searcher, ok := known.AtSource.(atsource.Searcher); !ok || searcher.Table != table {
		t.Fatalf("the store asks at the source through %#v", known.AtSource)
	}
}

func TestThePhaseHRoutesListTheAgentOfEachLoadedPlan(t *testing.T) {
	plans := server.NewPlans(os.DirFS(plansDir(t)), func(*plan.Plan) error { return nil })
	if err := plans.Reload(); err != nil {
		t.Fatalf("loading the plans: %v", err)
	}
	if names := agentsOf(plans)(); len(names) != 1 || names[0] == "" {
		t.Fatalf("got the agents %v, want the one loaded plan's agent", names)
	}
}
