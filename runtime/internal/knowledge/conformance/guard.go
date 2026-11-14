package conformance

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/suite"
	workerwire "github.com/baori-ai/baori/runtime/internal/worker/wire"
)

const (
	shelf    = "knowledge/policies"
	refunds  = shelf + "/refunds.md"
	question = "Can I get a refund on digital goods after 14 days?"
)

func folderOf() fstest.MapFS {
	file := func(text string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(text), ModTime: dayOf()} }
	return fstest.MapFS{
		refunds: file("# Refund policy\n\n## Digital goods\n\nDigital goods get a refund within 14 days. " +
			"After 14 days digital goods get store credit.\n"),
		shelf + "/delivery.md": file("# Delivery\n\nOrders ship in two days.\n"),
		shelf + "/returns.md":  file("# Returns\n\nReturn a parcel within 30 days for a refund.\n"),
	}
}

func setOf() *plan.Step {
	return &plan.Step{
		ID: policies, Kind: plan.KindKnowledge, Set: policies, Verb: plan.VerbSearch, DataClass: internal,
		Sources: []plan.KnowledgeSource{{Kind: plan.SourceFolder, Location: shelf}},
	}
}

func storeOf(d wire.Driver, folder fstest.MapFS) *knowledgestep.Store {
	return &knowledgestep.Store{Driver: d, Name: d.Declare().Driver, Folders: folder, Key: []byte("session key")}
}

func searched(t suite.T, s *knowledgestep.Store, set *plan.Step, asked string) knowledgestep.Outcome {
	t.Helper()
	outcome, err := knowledgestep.Run(context.Background(), s, knowledgestep.Line{Step: set, Question: asked})
	if err != nil {
		t.Fatalf("searching: %v", err)
	}
	return outcome
}

func passagesOf(t suite.T, outcome knowledgestep.Outcome) []wire.Passage {
	t.Helper()
	data, _ := json.Marshal(outcome.Output)
	var passages []wire.Passage
	if err := json.Unmarshal(data, &passages); err != nil {
		t.Fatal(err)
	}
	return passages
}

func many(n int) []wire.Passage {
	var found []wire.Passage
	for i := range n {
		text := strings.Repeat("refund digital goods ", 20+i)
		found = append(found, passage("big.md", "big.md#"+string(rune('a'+i)), text))
	}
	return found
}

// Guard runs the fifteen guard checks against a driver, the fake in this run.
func Guard(t *testing.T, fresh func() wire.Driver) {
	t.Helper()
	guardAll(suite.Of(t), fresh)
}

func guardAll(t suite.T, fresh func() wire.Driver) {
	t.Helper()
	g := func() *knowledgestep.Store { return storeOf(fresh(), folderOf()) }
	t.Run("1 a result never exceeds the budget", func(t suite.T) { budget(t, fresh()) })
	t.Run("2 a passage is never cut and the weakest is dropped whole", func(t suite.T) { neverCut(t, fresh()) })
	t.Run("3 every passage carries its source, address, data class and date", func(t suite.T) { carries(t, g()) })
	t.Run("4 everything returned is marked untrusted", func(t suite.T) { untrusted(t, g()) })
	t.Run("5 a source or document looser than its set is refused at sync", func(t suite.T) { looser(t, fresh()) })
	t.Run("6 when nothing fits well enough the search returns nothing", func(t suite.T) { nothingFits(t, g()) })
	t.Run("7 two near-identical passages count once", func(t suite.T) { once(t) })
	t.Run("8 no model is called in fakes mode and a folder source is searched by words", func(t suite.T) {
		byWords(t, fresh())
	})
	t.Run("9 embeddings are made only by the guard and the worker never holds a key", func(t suite.T) {
		noKeyInWorker(t, fresh())
	})
	t.Run("10 a search event carries passage ids and versions, never text and never a subject id",
		func(t suite.T) { eventShape(t, fresh()) })
	t.Run("11 a document deleted at its source is not found after the next sync", func(t suite.T) {
		deletedAtSource(t, fresh())
	})
	t.Run("12 a changed embedding model without a planned re-read is refused", func(t suite.T) {
		changedModel(t, fresh())
	})
	t.Run("13 a flow without the grant cannot search the set and no agent can write to it", func(t suite.T) {
		granted(t)
	})
	t.Run("14 erase removes the subject's documents", func(t suite.T) { erased(t, fresh()) })
	t.Run("15 with model shaping off the output is the original passages, in budget, with their sources",
		func(t suite.T) { shapedByCode(t, g()) })
	t.Run("15 with model shaping on the output fits the budget, is shaped, lists its sources and keeps the originals",
		func(t suite.T) { shapedByModel(t, fresh) })
}

func budget(t suite.T, d wire.Driver) {
	t.Helper()
	stored(t, d, knowledge.Tenant, wire.Document{
		Set: policies, Source: "folder", Document: "big.md", Version: "v1",
		Passages: many(8),
	})
	for _, maxKb := range []int{0, 1} {
		passages, err := knowledge.Search(context.Background(), d, knowledge.Query{
			Set: policies, Question: "refund digital goods", MaxKb: maxKb,
		})
		total := 0
		for _, each := range passages {
			total += knowledge.Size(each)
		}
		room := max(maxKb, knowledge.DefaultMaxKb*boolInt(maxKb == 0)) * 1024
		if err != nil || len(passages) == 0 || total > room {
			t.Fatalf("budget %d KB gave %d passages in %d bytes (%v)", maxKb, len(passages), total, err)
		}
	}
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func neverCut(t suite.T, d wire.Driver) {
	t.Helper()
	all := many(8)
	stored(t, d, knowledge.Tenant, wire.Document{
		Set: policies, Source: "folder", Document: "big.md", Version: "v1",
		Passages: all,
	})
	passages, _ := knowledge.Search(context.Background(), d, knowledge.Query{
		Set: policies, Question: "refund digital goods", MaxKb: 1,
	})
	texts := map[string]string{}
	for _, each := range all {
		texts[each.Address] = each.Text
	}
	if len(passages) == 0 || len(passages) == len(all) {
		t.Fatalf("the budget kept %d of %d passages", len(passages), len(all))
	}
	for _, each := range passages {
		if texts[each.Address] != each.Text {
			t.Fatalf("passage %s was cut", each.Address)
		}
	}
}

func carries(t suite.T, s *knowledgestep.Store) {
	t.Helper()
	for _, each := range passagesOf(t, searched(t, s, setOf(), question)) {
		if each.Source.Name == "" || each.Address == "" || each.DataClass == "" || each.Date.IsZero() {
			t.Fatalf("a passage lacks its place: %+v", each)
		}
	}
}

func untrusted(t suite.T, s *knowledgestep.Store) {
	t.Helper()
	passages := passagesOf(t, searched(t, s, setOf(), question))
	for _, each := range passages {
		if !each.Untrusted {
			t.Fatalf("passage %s is not marked untrusted", each.Address)
		}
	}
	if len(passages) == 0 {
		t.Fatal("the search found nothing to mark")
	}
}

func looser(t suite.T, d wire.Driver) {
	t.Helper()
	looser := knowledge.Placement{Set: "personal", Source: internal, Name: "drive"}
	if _, err := knowledge.ClassOf(looser); !errors.Is(err, knowledge.ErrLooser) {
		t.Fatalf("a looser source gave %v", err)
	}
	set := setOf()
	set.DataClass = "personal"
	set.Sources[0].DataClass = "public"
	if _, err := storeOf(d, folderOf()).ReadIn(context.Background(), set); !errors.Is(err, knowledge.ErrLooser) {
		t.Fatalf("reading a looser source in gave %v", err)
	}
}

func nothingFits(t suite.T, s *knowledgestep.Store) {
	t.Helper()
	if passages := passagesOf(t, searched(t, s, setOf(), "warranty for a laptop battery")); len(passages) != 0 {
		t.Fatalf("a question nothing fits gave %d passages", len(passages))
	}
}

func once(t suite.T) {
	t.Helper()
	a := passage("a.md", "a.md#1", "digital goods get a refund within 14 days")
	b := passage("b.md", "b.md#1", "digital goods get a refund within 14 days.")
	if taken := knowledge.Fill([]wire.Passage{a, b}, 2); len(taken) != 1 {
		t.Fatalf("two near-identical passages took %d places", len(taken))
	}
}

func byWords(t suite.T, d wire.Driver) {
	t.Helper()
	s := storeOf(meaningless{Driver: d, t: t}, folderOf())
	outcome := searched(t, s, setOf(), question)
	if outcome.Value["search"] != "words" || len(passagesOf(t, outcome)) == 0 {
		t.Fatalf("the search said %v", outcome.Value)
	}
}

// vectorless fails a test when a document reaches the driver with vectors the guard did not make.
type vectorless struct {
	wire.Driver
	t suite.T
}

func (v vectorless) StoreDocument(ctx context.Context, tenant string, document wire.Document) (int, int, error) {
	if len(document.Vectors) > 0 {
		v.t.Fatal("a document reached the driver with vectors in fakes mode")
	}
	return v.Driver.StoreDocument(ctx, tenant, document)
}

func noKeyInWorker(t suite.T, d wire.Driver) {
	t.Helper()
	searched(t, storeOf(vectorless{Driver: meaningless{Driver: d, t: t}, t: t}, folderOf()), setOf(), question)
	for _, shape := range []reflect.Type{reflect.TypeFor[workerwire.MapRequest](), reflect.TypeFor[knowledgestep.Line]()} {
		for i := range shape.NumField() {
			field := shape.Field(i)
			if name := strings.ToLower(field.Name); strings.Contains(name, "key") || strings.Contains(name, "secret") {
				t.Fatalf("%s carries %s", shape.Name(), field.Name)
			}
		}
	}
}
