package knowledgestep_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/knowledge/fake"
)

const giftCards = "Do gift cards expire?"

func documents(text any) map[string]any {
	return map[string]any{"documents": map[string]any{"gift-cards.md": text}}
}

func readFakes(store *knowledgestep.Store, answer any) error {
	return store.ReadFakes(context.Background(), policies(), answer, time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC))
}

func TestKnowledgeFakeDocumentsStandInForTheConnectionSourceOnceASession(t *testing.T) {
	store := &knowledgestep.Store{Driver: fake.New(), Name: fake.Name, Folders: shop()}
	if !store.FakesWanted(policies()) {
		t.Fatal("a set with a connection source does not wait for its fake documents")
	}
	if err := readFakes(store, documents("# Gift cards\n\nGift cards never expire.\n")); err != nil {
		t.Fatal(err)
	}
	if store.FakesWanted(policies()) || readFakes(store, documents(7)) != nil {
		t.Fatal("the fake documents were not read once")
	}
	asked := knowledgestep.Line{Step: policies(), Question: giftCards}
	outcome, err := knowledgestep.Run(context.Background(), store, asked)
	if err != nil || len(outcome.Output) == 0 {
		t.Fatalf("got %v %v", outcome.Output, err)
	}
	if first, _ := outcome.Output[0].(map[string]any); !strings.Contains(first["text"].(string), "never expire") {
		t.Fatalf("the fake document was not searched: %v", outcome.Output)
	}
}

func TestKnowledgeFakeDocumentsAreWantedOnlyForAConnectionSourceInFakesMode(t *testing.T) {
	folderOnly := policies()
	folderOnly.Sources = folderOnly.Sources[:1]
	var none *knowledgestep.Store
	live := &knowledgestep.Store{Driver: fake.New(), Name: fake.Name}
	fakes := &knowledgestep.Store{Driver: fake.New(), Name: fake.Name, Folders: shop()}
	if none.FakesWanted(policies()) || live.FakesWanted(policies()) || fakes.FakesWanted(folderOnly) {
		t.Fatal("fake documents are wanted where no connection source stands in")
	}
}

func TestKnowledgeFakeDocumentsThatAreNotTextOrAreLooserThanTheSetAreRefused(t *testing.T) {
	store := &knowledgestep.Store{Driver: fake.New(), Name: fake.Name, Folders: shop()}
	if err := readFakes(store, documents(7)); !errors.Is(err, knowledgestep.ErrFake) {
		t.Fatalf("got %v", err)
	}
	looser := &knowledgestep.Store{Driver: fake.New(), Name: fake.Name, Folders: shop()}
	public := documents("---\ndataClass: public\n---\n# Gift cards\n")
	if err := readFakes(looser, public); !errors.Is(err, knowledgestep.ErrStore) {
		t.Fatalf("got %v", err)
	}
}
