package postgres_test

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"testing"
	"testing/fstest"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/syncs"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/postgres"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
)

const (
	smallModel = "openai:text-embedding-3-small"
	largeModel = "openai:text-embedding-3-large"
	rulesDir   = "knowledge/policies"
)

func holds(t *testing.T, ok bool, format string, args ...any) {
	t.Helper()
	if !ok {
		t.Fatalf(format, args...)
	}
}

// declaredMeaning is the store's knowledge declared as searching by meaning, so a sync embeds on any server.
type declaredMeaning struct{ *sqlstore.Knowledge }

func (d declaredMeaning) Declare() wire.Declaration {
	declared := d.Knowledge.Declare()
	declared.Abilities.Meaning = true
	return declared
}

func syncsOver(k *sqlstore.Knowledge, set *plan.Step) *syncs.Service {
	return &syncs.Service{
		Driver: declaredMeaning{k}, Audit: slog.New(slog.NewJSONHandler(io.Discard, nil)),
		Folders: fstest.MapFS{
			rulesDir + "/returns.md":  {Data: []byte("# Returns\n\nShoes come back within 30 days.\n")},
			rulesDir + "/delivery.md": {Data: []byte("# Delivery\n\nParcels reach Belgium in 3 days.\n")},
		},
		Sets: func(name string) (*plan.Step, bool) { return set, name == policies },
		Pricing: func(set *plan.Step) *knowledge.Pricing {
			return &knowledge.Pricing{Model: set.Embedding, Dimensions: 3, Cost: func(tokens int) *events.Cost {
				return &events.Cost{TokensIn: tokens}
			}}
		},
		Embed: func(*plan.Step) knowledge.Embedder {
			return func(_ context.Context, texts []string) ([][]float64, *events.Cost, error) {
				vectors := make([][]float64, len(texts))
				for at := range texts {
					vectors[at] = []float64{1, 0, 0}
				}
				return vectors, &events.Cost{TokensIn: len(texts)}, nil
			}
		},
	}
}

func syncOnce(t *testing.T, s *syncs.Service, goAhead bool) (syncs.Planned, syncs.Applied) {
	t.Helper()
	planned, err := s.Plan(context.Background(), policies)
	holds(t, err == nil, "plan: %v", err)
	applied, err := s.Apply(context.Background(), policies, planned.Token, goAhead)
	holds(t, err == nil, "apply: %v", err)
	return planned, applied
}

func TestAC46OnPostgresSyncPlansReReadOnModelChangeAndARestartResumesTheOnePlan(t *testing.T) {
	ctx := context.Background()
	in := schemaIn(t, server(t))
	s := open(t, in)
	set := &plan.Step{
		ID: policies, Kind: plan.KindKnowledge, Set: policies, Verb: plan.VerbSearch, DataClass: "internal",
		Embedding: smallModel, Sources: []plan.KnowledgeSource{{Kind: plan.SourceFolder, Location: rulesDir}},
	}
	syncOnce(t, syncsOver(s.Knowledge(postgres.Name), set), true)
	set.Embedding = largeModel
	planned, _ := syncOnce(t, syncsOver(s.Knowledge(postgres.Name), set), false)
	holds(t, planned.ReRead != nil, "a model change planned no re-read")
	_ = s.Close()
	again := open(t, in)
	defer func() { _ = again.Close() }()
	k := again.Knowledge(postgres.Name)
	held, found, err := k.ReReadOf(ctx, knowledge.Tenant, policies)
	holds(t, err == nil, "reading the plan: %v", err)
	holds(t, found, "the restart forgot the re-read")
	holds(t, held == *planned.ReRead, "after the restart the plan is %+v", held)
	resumed, applied := syncOnce(t, syncsOver(k, set), true)
	holds(t, len(resumed.Report.Waiting) == 2, "the resumed re-read reads %+v", resumed.Report)
	holds(t, applied.Switched, "the resumed re-read did not switch: %+v", applied)
	model, _ := k.HeldModel(ctx, knowledge.Tenant, policies)
	holds(t, model == largeModel, "after the switch the set holds %q", model)
	_, found, _ = k.ReReadOf(ctx, knowledge.Tenant, policies)
	holds(t, !found, "the plan row outlived the switch")
}

// beforeReRead is the schema version before the knowledge re-read plans.
const beforeReRead = 6

func TestAC47OnPostgresTheReReadVersionStepsDownAndThePreviousReleaseOpensTheStore(t *testing.T) {
	ctx := context.Background()
	in := schemaIn(t, server(t))
	s := open(t, in)
	reRead := store.ReRead{Set: policies, From: smallModel, To: largeModel, Copy: store.ReReadCopy(policies, largeModel)}
	holds(t, s.Knowledge(postgres.Name).PlanReRead(ctx, "t", reRead) == nil, "planning failed")
	for range s.Current() - beforeReRead {
		holds(t, s.StepDown(ctx) == nil, "the step down failed")
	}
	_ = s.Close()
	db, err := sql.Open("pgx", in)
	holds(t, err == nil, "open: %v", err)
	older, err := sqlstore.New(ctx, db, connection,
		sqlstore.Dialect{Steps: postgres.Steps()[:beforeReRead], Numbered: true})
	holds(t, err == nil, "the previous release could not open the stepped down store: %v", err)
	_ = older.Close()
	again := open(t, in)
	defer func() { _ = again.Close() }()
	_, found, err := again.Knowledge(postgres.Name).ReReadOf(ctx, "t", policies)
	holds(t, err == nil, "reading the plan: %v", err)
	holds(t, !found, "a re-read pending before the rollback came back")
}

func TestAC48OnPostgresTheOldVectorsAnswerUntilTheSwitchWritesTheNewOnes(t *testing.T) {
	ctx := context.Background()
	k := withMeaning(t, true).Knowledge(postgres.Name)
	old := documentWith("returns.md", "money back within 14 days", []float64{1, 0, 0})
	old.Model = smallModel
	_, _, err := k.StoreDocument(ctx, tenant, old)
	holds(t, err == nil, "storing: %v", err)
	reRead := store.ReRead{Set: policies, From: smallModel, To: largeModel, Copy: store.ReReadCopy(policies, largeModel)}
	holds(t, k.PlanReRead(ctx, tenant, reRead) == nil, "planning failed")
	fresh := documentWith("returns.md", "money back within 30 days", []float64{0, 1, 0})
	fresh.Set, fresh.Model = reRead.Copy, largeModel
	_, _, err = k.StoreDocument(ctx, tenant, fresh)
	holds(t, err == nil, "storing in the copy: %v", err)
	search := wire.Search{Tenant: tenant, Set: policies, Vector: []float64{1, 0, 0}, Model: smallModel}
	found, err := k.SearchMeaning(ctx, search)
	holds(t, err == nil && len(found) == 1, "during the re-read the search gave %+v (%v)", found, err)
	holds(t, found[0].Text == old.Passages[0].Text, "during the re-read the search read %q", found[0].Text)
	holds(t, k.CompleteReRead(ctx, tenant, policies) == nil, "the switch failed")
	search.Model, search.Vector = largeModel, []float64{0, 1, 0}
	found, err = k.SearchMeaning(ctx, search)
	holds(t, err == nil && len(found) == 1, "after the switch the search gave %+v (%v)", found, err)
	holds(t, found[0].Text == fresh.Passages[0].Text, "after the switch the search read %q", found[0].Text)
}
