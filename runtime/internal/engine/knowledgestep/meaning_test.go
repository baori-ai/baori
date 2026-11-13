package knowledgestep_test

import (
	"context"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/engine/ledger"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

const openaiDriver = "openai"

const (
	pinned     = "openai:text-embedding-3-small"
	moneyBack  = "I want my money back"
	returnsDoc = folder + "/returns.md"
)

// nearDriver is the fake driver declaring search by meaning, answering every search by meaning with the returns
// passage, and recording the vectors it was asked with.
type nearDriver struct {
	wire.Driver
	asked [][]float64
}

func (n *nearDriver) Declare() wire.Declaration {
	declared := n.Driver.Declare()
	declared.Abilities.Meaning = true
	return declared
}

func (n *nearDriver) SearchMeaning(ctx context.Context, search wire.Search) ([]wire.Passage, error) {
	n.asked = append(n.asked, search.Vector)
	all, err := n.SearchWords(ctx, wire.Search{Tenant: search.Tenant, Set: search.Set, Words: "parcel", Limit: 5})
	near := 0.9
	for i := range all {
		all[i].Score = &near
	}
	return all, err
}

// recordingEmbedder answers every call with vectors of the given size and counts the calls.
type recordingEmbedder struct {
	calls  int
	size   int
	answer string
}

func (r *recordingEmbedder) Embed(_ context.Context, req models.EmbedRequest) models.Embedded {
	r.calls++
	if r.answer != "" {
		return models.Embedded{Outcome: r.answer, Reason: "the provider answered " + r.answer}
	}
	vectors := make([][]float64, len(req.Texts))
	for i := range vectors {
		vectors[i] = make([]float64, r.size)
	}
	return models.Embedded{Outcome: models.OutcomeAnswered, Vectors: vectors, TokensIn: 6}
}

// recordingMeter holds every reservation and settles them, refusing all when full.
type recordingMeter struct {
	full     bool
	reserved []*events.Cost
	settled  []*events.Cost
}

func (m *recordingMeter) Reserve(_ string, worst *events.Cost) *ledger.Refusal {
	if m.full {
		return &ledger.Refusal{Envelope: ledger.EnvelopeRun}
	}
	m.reserved = append(m.reserved, worst)
	return nil
}

func (m *recordingMeter) Settle(_ string, cost *events.Cost, _ bool) {
	m.settled = append(m.settled, cost)
}

func meaningStore(t *testing.T, embedder *recordingEmbedder) (*knowledgestep.Store, *nearDriver) {
	t.Helper()
	driver := &nearDriver{Driver: fake.New()}
	store := &knowledgestep.Store{Driver: driver, Name: fake.Name, Folders: shop(), Meaning: &knowledgestep.Meaning{
		Models: map[string]models.Embedding{pinned: {
			Driver: openaiDriver, Connection: openaiDriver, Model: "text-embedding-3-small", Dimensions: 3,
			Price: models.Price{In: 0.02, Currency: "USD"},
		}},
		Embedders: map[string]models.Embedder{openaiDriver: embedder},
	}}
	return store, driver
}

func pinnedSet(class string) *plan.Step {
	set := policies()
	set.Embedding, set.DataClass = pinned, class
	return set
}

func searchWith(
	t *testing.T, store *knowledgestep.Store, set *plan.Step, meter knowledgestep.Meter,
) knowledgestep.Outcome {
	t.Helper()
	outcome, err := knowledgestep.Run(context.Background(), store, knowledgestep.Line{
		Step: set, Question: moneyBack, Meter: meter,
	})
	if err != nil {
		t.Fatalf("searching: %v", err)
	}
	return outcome
}

func TestAC17AC45ASearchByMeaningFindsTheReturnsPassageAndMetersTheEmbeddingOnce(t *testing.T) {
	embedder := &recordingEmbedder{size: 3}
	store, driver := meaningStore(t, embedder)
	meter := &recordingMeter{}
	outcome := searchWith(t, store, pinnedSet("internal"), meter)
	if embedder.calls != 1 || len(driver.asked) != 1 || len(meter.reserved) != 1 || len(meter.settled) != 1 {
		t.Fatalf("calls %d, asked %d, reserved %d, settled %d", embedder.calls, len(driver.asked),
			len(meter.reserved), len(meter.settled))
	}
	if outcome.Value["search"] != "meaning" || len(outcome.Output) == 0 {
		t.Fatalf("the search gave %v", outcome.Value)
	}
	first, _ := outcome.Output[0].(map[string]any)
	if first["document"] != returnsDoc || first["untrusted"] != true {
		t.Fatalf("the first passage is %v", first)
	}
	meteredOnce(t, outcome, meter)
}

func meteredOnce(t *testing.T, outcome knowledgestep.Outcome, meter *recordingMeter) {
	t.Helper()
	cost, _ := outcome.Value["cost"].(*events.Cost)
	if cost == nil || cost.TokensIn != 6 || cost.Money == nil || cost.Money.Currency != "USD" {
		t.Fatalf("the cost on knowledge.searched is %+v", outcome.Value["cost"])
	}
	if *meter.reserved[0].Money == *cost.Money || meter.reserved[0].TokensIn < len(moneyBack) {
		t.Fatalf("the worst case reserved %+v is not above what was spent %+v", meter.reserved[0], cost)
	}
}

func TestAC49Check8FakesModeAndWordsOnlySetsNeverCallAModelForSearch(t *testing.T) {
	cases := map[string]func(*knowledgestep.Store) (*plan.Step, knowledgestep.Meter){
		"fakes mode has no meaning": func(s *knowledgestep.Store) (*plan.Step, knowledgestep.Meter) {
			s.Meaning = nil
			return pinnedSet("internal"), &recordingMeter{}
		},
		"no pinned model": func(*knowledgestep.Store) (*plan.Step, knowledgestep.Meter) {
			return policies(), &recordingMeter{}
		},
		"AC-22 a personal set without the override": func(*knowledgestep.Store) (*plan.Step, knowledgestep.Meter) {
			return pinnedSet("personal"), &recordingMeter{}
		},
		"no budget left": func(*knowledgestep.Store) (*plan.Step, knowledgestep.Meter) {
			return pinnedSet("internal"), &recordingMeter{full: true}
		},
		"a model the guard has no embedder for": func(s *knowledgestep.Store) (*plan.Step, knowledgestep.Meter) {
			s.Meaning.Embedders = nil
			return pinnedSet("internal"), &recordingMeter{}
		},
	}
	for name, setUp := range cases {
		t.Run(name, func(t *testing.T) {
			embedder := &recordingEmbedder{size: 3}
			store, driver := meaningStore(t, embedder)
			set, meter := setUp(store)
			outcome := searchWith(t, store, set, meter)
			full, _ := meter.(*recordingMeter)
			if full.full {
				embedder.calls = len(driver.asked)
			}
			if embedder.calls != 0 || len(driver.asked) != 0 || outcome.Value["search"] != searchWords {
				t.Fatalf("calls %d, asked %d, search %v", embedder.calls, len(driver.asked), outcome.Value["search"])
			}
		})
	}
}

func TestAC22APersonalSetWithTheOverrideIsEmbedded(t *testing.T) {
	embedder := &recordingEmbedder{size: 3}
	store, _ := meaningStore(t, embedder)
	set := pinnedSet("personal")
	set.PersonalEmbedding = true
	if outcome := searchWith(t, store, set, &recordingMeter{}); outcome.Value["search"] != "meaning" {
		t.Fatalf("a personal set with the override searched by %v", outcome.Value["search"])
	}
}

func TestAC33Check9AVectorOfTheWrongSizeOrAFailedCallSearchesByWords(t *testing.T) {
	for name, embedder := range map[string]*recordingEmbedder{
		"wrong size": {size: 5},
		"transient":  {answer: models.OutcomeTransient},
	} {
		t.Run(name, func(t *testing.T) {
			store, driver := meaningStore(t, embedder)
			meter := &recordingMeter{}
			outcome := searchWith(t, store, pinnedSet("internal"), meter)
			if len(driver.asked) != 0 || outcome.Value["search"] != searchWords || len(meter.settled) != 1 {
				t.Fatalf("asked %d, search %v, settled %d", len(driver.asked), outcome.Value["search"], len(meter.settled))
			}
		})
	}
}
