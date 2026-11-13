package knowledge_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

const (
	policyFolder = "knowledge/policies"
	returnsMD    = policyFolder + "/returns.md"
	deliveryMD   = policyFolder + "/delivery.md"
	canaryEmail  = "sara.canary@example.com"
)

// meaningful is the fake driver declaring search by meaning, counting what it stores, and failing a store when told.
type meaningful struct {
	wire.Driver
	stores  int
	vectors int
	failAt  int
}

func (m *meaningful) Declare() wire.Declaration {
	declared := m.Driver.Declare()
	declared.Abilities.Meaning = true
	return declared
}

func (m *meaningful) StoreDocument(ctx context.Context, tenant string, doc wire.Document) (int, int, error) {
	m.stores++
	if m.failAt > 0 && m.stores >= m.failAt {
		return 0, 0, errors.New("the store stopped")
	}
	m.vectors += len(doc.Vectors)
	return m.Driver.StoreDocument(ctx, tenant, doc)
}

func syncFolder(extra map[string]string) fstest.MapFS {
	at := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	files := map[string]string{
		returnsMD:  "# Returns\n\n## Worn shoes\n\nShoes worn once can be returned within 30 days.\n",
		deliveryMD: "# Delivery\n\n## Netherlands\n\nOrders reach the Netherlands in two days.\n",
	}
	for name, text := range extra {
		files[name] = text
	}
	fsys := fstest.MapFS{}
	for name, text := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(text), ModTime: at}
	}
	return fsys
}

func policySet(class string) *plan.Step {
	return &plan.Step{
		ID: policiesSet, Kind: plan.KindKnowledge, Set: policiesSet, Verb: plan.VerbSearch, DataClass: class,
		Embedding: "openai:text-embedding-3-small",
		Sources:   []plan.KnowledgeSource{{Kind: plan.SourceFolder, Location: policyFolder}},
	}
}

func pricing() *knowledge.Pricing {
	return &knowledge.Pricing{Model: "openai:text-embedding-3-small", Dimensions: 3, Cost: func(tokens int) *events.Cost {
		return &events.Cost{TokensIn: tokens, Money: &plan.Money{Amount: float64(tokens) / 1e6, Currency: "USD"}}
	}}
}

type embedCounter struct{ calls, texts int }

func (e *embedCounter) embed(_ context.Context, texts []string) ([][]float64, *events.Cost, error) {
	e.calls++
	e.texts += len(texts)
	vectors := make([][]float64, len(texts))
	for i := range vectors {
		vectors[i] = []float64{1, 0, 0}
	}
	return vectors, &events.Cost{TokensIn: 10 * len(texts), Money: &plan.Money{Amount: 0.01, Currency: "USD"}}, nil
}

func planOf(t *testing.T, d wire.Driver, set *plan.Step, fsys fstest.MapFS) knowledge.Planned {
	t.Helper()
	planned, err := knowledge.Plan(context.Background(), d, set,
		[]knowledge.Reader{knowledge.Folder{FS: fsys, Source: set.Sources[0]}}, pricing())
	if err != nil {
		t.Fatalf("planning the sync: %v", err)
	}
	return planned
}

func apply(t *testing.T, d wire.Driver, planned knowledge.Planned, embed knowledge.Embedder) knowledge.Applied {
	t.Helper()
	applied, err := planned.Apply(context.Background(), d, embed)
	if err != nil {
		t.Fatalf("applying the sync: %v", err)
	}
	return applied
}

func found(t *testing.T, d wire.Driver, words string) int {
	t.Helper()
	passages, err := knowledge.Search(context.Background(), d, knowledge.Query{Set: policiesSet, Question: words})
	if err != nil {
		t.Fatalf("searching: %v", err)
	}
	return len(passages)
}

func TestAC5AC6AC32ADeclinedGoAheadEmbedsNothingFindsByWordsAndShowsTheSameReportAgain(t *testing.T) {
	d := &meaningful{Driver: fake.New()}
	first := planOf(t, d, policySet("internal"), syncFolder(nil))
	if first.Report.ToEmbed == 0 || first.Report.Cost == nil || len(first.Report.New) != 2 {
		t.Fatalf("the report before any spend is %+v", first.Report)
	}
	applied := apply(t, d, first, nil)
	if d.vectors != 0 || applied.Embedded != 0 || applied.Waiting == 0 || applied.Outcome != knowledge.OutcomeDeclined {
		t.Fatalf("a declined sync gave %+v with %d vectors", applied, d.vectors)
	}
	if found(t, d, "worn shoes returned") == 0 {
		t.Fatalf("a new document of a declined sync is not found by words")
	}
	sameReportAgain(t, d, first)
}

func sameReportAgain(t *testing.T, d wire.Driver, first knowledge.Planned) {
	t.Helper()
	again := planOf(t, d, policySet("internal"), syncFolder(nil))
	if again.Report.ToEmbed != first.Report.ToEmbed || *again.Report.Cost.Money != *first.Report.Cost.Money ||
		len(again.Report.Waiting) != 2 || len(again.Report.New)+len(again.Report.Changed) != 0 {
		t.Fatalf("the second report is %+v, the first %+v", again.Report, first.Report)
	}
}

func TestAC36AC28AnUnchangedSourceWritesNothingAndAStoppedSyncNeverPaysTwice(t *testing.T) {
	d := &meaningful{Driver: fake.New(), failAt: 2}
	counter := &embedCounter{}
	planned := planOf(t, d, policySet("internal"), syncFolder(nil))
	if _, err := planned.Apply(context.Background(), d, counter.embed); err == nil {
		t.Fatalf("the stopped sync gave no error")
	}
	if found(t, d, "delivery to the netherlands") == 0 {
		t.Fatalf("the set is empty after a stopped sync")
	}
	d.failAt = 0
	rest := planOf(t, d, policySet("internal"), syncFolder(nil))
	apply(t, d, rest, counter.embed)
	if counter.calls != 3 || rest.Report.Unchanged != 1 {
		t.Fatalf("embed calls %d, unchanged %d: a document embedded before was paid again", counter.calls,
			rest.Report.Unchanged)
	}
	stores := d.stores
	still := planOf(t, d, policySet("internal"), syncFolder(nil))
	applied := apply(t, d, still, counter.embed)
	if d.stores != stores || counter.calls != 3 || still.Report.ToEmbed != 0 || applied.Documents != 0 {
		t.Fatalf("an unchanged source wrote %d documents and embedded %d times", d.stores-stores, counter.calls)
	}
}

func TestAC11ADocumentDeletedAtItsSourceIsNoLongerFound(t *testing.T) {
	d := &meaningful{Driver: fake.New()}
	apply(t, d, planOf(t, d, policySet("internal"), syncFolder(nil)), nil)
	gone := syncFolder(nil)
	delete(gone, returnsMD)
	planned := planOf(t, d, policySet("internal"), gone)
	apply(t, d, planned, nil)
	if len(planned.Report.Deleted) != 1 || found(t, d, "worn shoes returned") != 0 {
		t.Fatalf("the deleted document is still found: %+v", planned.Report)
	}
}

func TestAC23APersonalValueIsNamedByDocumentAndKindNeverByValue(t *testing.T) {
	d := &meaningful{Driver: fake.New()}
	planned := planOf(t, d, policySet("internal"), syncFolder(map[string]string{
		policyFolder + "/notes.md": "# Notes\n\nWrite to " + canaryEmail + " for a refund.\n",
	}))
	data, _ := json.Marshal(planned.Report)
	event, _ := json.Marshal(planned.Event(apply(t, d, planned, nil)))
	if len(planned.Report.Personal) != 1 || planned.Report.Personal[0].Kinds[0] != "an email address" ||
		strings.Contains(string(data)+string(event), canaryEmail) {
		t.Fatalf("the report is %s and the event %s", data, event)
	}
}

func TestAC22APersonalSetIsWordsOnlyUnlessItsClassDeclaresTheOverride(t *testing.T) {
	d := &meaningful{Driver: fake.New()}
	if planned := planOf(t, d, policySet("personal"), syncFolder(nil)); planned.Report.ToEmbed != 0 ||
		planned.Report.Embedding != "" {
		t.Fatalf("a personal set without the override would embed: %+v", planned.Report)
	}
	set := policySet("personal")
	set.PersonalEmbedding = true
	planned := planOf(t, d, set, syncFolder(nil))
	applied := apply(t, d, planned, nil)
	event := planned.Event(applied)
	if !planned.Report.PersonalOverride || len(planned.Report.Personal) != 2 || applied.Waiting == 0 ||
		event["personalOverride"] != true {
		t.Fatalf("the override sync gave %+v and %v", planned.Report, event)
	}
}

func TestAC24AC25AC42RefusedAndUnreadDocumentsAreNamedAndTheSyncGoesOn(t *testing.T) {
	d := &meaningful{Driver: fake.New()}
	planned := planOf(t, d, policySet("internal"), syncFolder(map[string]string{
		policyFolder + "/loose.md": "---\ndataClass: public\n---\n# Loose\n\nA public note.\n",
		policyFolder + "/logo.png": "png",
		policyFolder + "/big.md":   strings.Repeat("a", knowledge.MaxDocumentBytes+1),
	}))
	if len(planned.Report.Refused) != 1 || !strings.Contains(planned.Report.Refused[0].Reason, "looser") ||
		len(planned.Report.NotRead) != 2 || len(planned.Report.New) != 2 {
		t.Fatalf("the report is %+v", planned.Report)
	}
	escape := policySet("internal")
	escape.Sources[0].Location = "../outside"
	if planned := planOf(t, d, escape, syncFolder(nil)); len(planned.Report.Refused) != 1 {
		t.Fatalf("a folder leaving the app was not refused: %+v", planned.Report)
	}
	looser := policySet("internal")
	looser.Sources[0].DataClass = "public"
	if planned := planOf(t, d, looser, syncFolder(nil)); len(planned.Report.Refused) != 1 ||
		len(planned.Report.New) != 0 {
		t.Fatalf("a source looser than its set was not refused: %+v", planned.Report)
	}
}

func TestAC24ALinkOutOfTheFolderIsRefusedAndNothingOutsideIsRead(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.md")
	if err := os.WriteFile(outside, []byte("# Secret\n\nOutside the app.\n"), 0o600); err != nil {
		t.Fatalf("writing: %v", err)
	}
	folder := filepath.Join(root, "knowledge", policiesSet)
	if err := os.MkdirAll(folder, 0o750); err != nil {
		t.Fatalf("making the folder: %v", err)
	}
	if err := os.Symlink(outside, filepath.Join(folder, "secret.md")); err != nil {
		t.Fatalf("linking: %v", err)
	}
	set := policySet("internal")
	planned, err := knowledge.Plan(context.Background(), &meaningful{Driver: fake.New()}, set,
		[]knowledge.Reader{knowledge.Folder{FS: os.DirFS(root), Source: set.Sources[0]}}, nil)
	if err != nil || len(planned.Report.Refused) != 1 || len(planned.Report.New) != 0 {
		t.Fatalf("the link gave %+v (%v)", planned.Report, err)
	}
}

type brokenSource struct{}

func (brokenSource) Name() string { return driveConnection }

func (brokenSource) Read(context.Context, *plan.Step) (knowledge.Listing, error) {
	return knowledge.Listing{}, errors.New("the drive connection did not answer")
}

func TestAC27AC56AnUnreachableSourceIsNamedTheOthersSyncAndTheEventHoldsCountsOnly(t *testing.T) {
	d := &meaningful{Driver: fake.New()}
	set := policySet("internal")
	planned, err := knowledge.Plan(context.Background(), d, set, []knowledge.Reader{
		brokenSource{}, knowledge.Folder{FS: syncFolder(nil), Source: set.Sources[0]},
	}, pricing())
	if err != nil {
		t.Fatalf("planning: %v", err)
	}
	applied := apply(t, d, planned, (&embedCounter{}).embed)
	if len(planned.Report.Failed) != 1 || planned.Report.Failed[0].Name != driveConnection ||
		applied.Outcome != knowledge.OutcomePartial || applied.Documents != 2 {
		t.Fatalf("the report %+v and applied %+v", planned.Report, applied)
	}
	event, _ := json.Marshal(planned.Event(applied))
	if strings.Contains(string(event), "returns") || strings.Contains(string(event), "worn") {
		t.Fatalf("the event names a document or its text: %s", event)
	}
}

func TestAC5TheReportNamesOnlyTheDocumentsWithNoHeadingsAsWithoutStructure(t *testing.T) {
	notes := policyFolder + "/notes.md"
	fsys := syncFolder(map[string]string{notes: "# Notes\n\nOne long page with no headings under its title.\n"})
	planned := planOf(t, fake.New(), policySet(""), fsys)
	if len(planned.Report.Unstructured) != 1 || planned.Report.Unstructured[0] != notes {
		t.Fatalf("documents without structure: %v", planned.Report.Unstructured)
	}
	synced, err := knowledge.ReadFolders(context.Background(), fake.New(), fsys, policySet(""))
	if err != nil || synced.Unstructured != 1 || synced.Documents != 3 {
		t.Fatalf("read in %+v (%v)", synced, err)
	}
}
