package knowledgestep_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

const searchWords = "words"

const (
	folder   = "knowledge/policies"
	refunds  = folder + "/refunds.md"
	setName  = "policies"
	question = "Can I get a refund on digital goods after 14 days?"
)

var errDown = errors.New("the store is down")

func shop() fstest.MapFS {
	at := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	file := func(text string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(text), ModTime: at} }
	return fstest.MapFS{
		refunds: file("# Refund policy\n\n## Digital goods\n\nDigital goods get a refund within 14 days. " +
			"After 14 days digital goods get store credit.\n"),
		folder + "/delivery.md": file("# Delivery\n\nOrders ship in two days.\n"),
		folder + "/returns.md":  file("# Returns\n\nReturn a parcel within 30 days.\n"),
		folder + "/warranty.md": file("# Warranty\n\nDevices carry two years of warranty.\n"),
		folder + "/contact.txt": file("Write to the shop and a person answers within a day.\n"),
		folder + "/logo.png":    file("not text"),
	}
}

func policies() *plan.Step {
	return &plan.Step{
		ID: setName, Kind: plan.KindKnowledge, Set: setName, Verb: plan.VerbSearch, DataClass: "internal",
		Sources: []plan.KnowledgeSource{{Kind: plan.SourceFolder, Location: folder}, {
			Kind: plan.SourceConnection, Connection: "drive", Location: "Policies",
		}},
	}
}

func search(t *testing.T, store *knowledgestep.Store) knowledgestep.Outcome {
	t.Helper()
	line := knowledgestep.Line{Step: policies(), Question: question}
	outcome, err := knowledgestep.Run(context.Background(), store, line)
	if err != nil {
		t.Fatalf("searching: %v", err)
	}
	return outcome
}

func TestKnowledgeGuard8AFolderInFakesModeIsReadInAndSearchedByWordsWithNoModel(t *testing.T) {
	driver := fake.New()
	store := &knowledgestep.Store{Driver: driver, Name: fake.Name, Folders: shop()}
	outcome := search(t, store)
	if len(outcome.Output) == 0 || outcome.Value["search"] != searchWords || driver.Declare().Abilities.Meaning {
		t.Fatalf("got %+v", outcome)
	}
	counted, _ := driver.Count(context.Background(), wire.Scope{Tenant: knowledge.Tenant, Set: setName})
	if counted.Documents != 5 {
		t.Fatalf("read in %d documents, want the five text files", counted.Documents)
	}
	first, _ := outcome.Output[0].(map[string]any)
	if first["address"] != "Refund policy > Digital goods" || first["untrusted"] != true {
		t.Fatalf("the best passage is %v", first)
	}
}

func TestKnowledgeGuard10KnowledgeSearchedCarriesPassageIDsAndVersionsOnly(t *testing.T) {
	outcome := search(t, &knowledgestep.Store{Driver: fake.New(), Name: fake.Name, Folders: shop()})
	data, _ := json.Marshal(outcome.Value)
	if strings.Contains(string(data), "store credit") || strings.Contains(string(data), "refund on digital") {
		t.Fatalf("knowledge.searched carries text: %s", data)
	}
	passages, _ := outcome.Value["passages"].([]any)
	ref, _ := passages[0].(map[string]any)
	if ref["id"] == nil || ref["version"] == nil || outcome.Value["budgetKb"] != knowledge.DefaultMaxKb {
		t.Fatalf("got %s", data)
	}
}

func TestKnowledgeGuard11ADocumentDeletedFromItsFolderIsNotFoundAfterReadingInAgain(t *testing.T) {
	files := shop()
	store := &knowledgestep.Store{Driver: fake.New(), Folders: files}
	if len(search(t, store).Output) == 0 {
		t.Fatal("the refund policy was not found")
	}
	delete(files, refunds)
	synced, err := store.ReadIn(context.Background(), policies())
	if err != nil || synced.Removed == 0 || synced.Documents != 4 {
		t.Fatalf("reading in again: %+v, %v", synced, err)
	}
	if got := search(t, store).Output; len(got) != 0 {
		t.Fatalf("a deleted document was found: %v", got)
	}
}

func TestKnowledgeGuard5ADocumentLooserThanItsSetIsRefusedWhenReadIn(t *testing.T) {
	files := shop()
	files[folder+"/open.md"] = &fstest.MapFile{Data: []byte("---\ndataClass: public\n---\n# Open\n\nRefunds.\n")}
	_, err := knowledgestep.Run(context.Background(), &knowledgestep.Store{Driver: fake.New(), Folders: files},
		knowledgestep.Line{Step: policies(), Question: question})
	if !errors.Is(err, knowledge.ErrLooser) || !strings.Contains(err.Error(), "open.md") {
		t.Fatalf("got %v", err)
	}
}

type downDriver struct {
	*fake.Driver
}

func (downDriver) SearchWords(context.Context, wire.Search) ([]wire.Passage, error) {
	return nil, errDown
}

func TestKnowledgeAFailingDriverFailsTheStepAndIsNeverAnEmptyResult(t *testing.T) {
	_, err := knowledgestep.Run(context.Background(), &knowledgestep.Store{Driver: downDriver{fake.New()}},
		knowledgestep.Line{Step: policies(), Question: question})
	if !errors.Is(err, knowledgestep.ErrStore) || !errors.Is(err, errDown) {
		t.Fatalf("got %v", err)
	}
	_, err = knowledgestep.Run(context.Background(), &knowledgestep.Store{Driver: fake.New(), Folders: fstest.MapFS{}},
		knowledgestep.Line{Step: policies(), Question: question})
	if !errors.Is(err, knowledgestep.ErrStore) {
		t.Fatalf("a missing folder gave %v", err)
	}
}

func TestKnowledgeASearchWithNoStoreOrNoQuestionFailsWithASentence(t *testing.T) {
	if _, err := knowledgestep.Run(context.Background(), nil, knowledgestep.Line{Step: policies()}); !errors.Is(err,
		knowledgestep.ErrNoStore) {
		t.Fatalf("no store gave %v", err)
	}
	for _, given := range []any{nil, " ", 4.0} {
		_, err := knowledgestep.Run(context.Background(), &knowledgestep.Store{Driver: fake.New()},
			knowledgestep.Line{Step: policies(), Question: given})
		if !errors.Is(err, knowledgestep.ErrQuestion) {
			t.Fatalf("%v gave %v", given, err)
		}
	}
	if synced, err := (&knowledgestep.Store{Driver: fake.New()}).ReadIn(context.Background(), policies()); err != nil ||
		synced.Documents != 0 {
		t.Fatalf("a store with no folders read in %+v, %v", synced, err)
	}
}
