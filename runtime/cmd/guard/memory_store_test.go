package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/models"

	"github.com/baori-ai/baori/runtime/internal/engine"
	memoryrules "github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/fake"
	mwire "github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
)

func envWith(value string) func(string) string {
	return func(string) string { return value }
}

func TestMemoryFakesKeepsMemoryForTheSessionUnderASessionKey(t *testing.T) {
	store, err := memoryOf(serving{options: serveOptions{mode: engine.ModeFakes}, env: envWith("")})
	if err != nil || store == nil || store.Name != fake.Name || store.Real || store.Sealer == nil || len(store.Key) != 32 {
		t.Fatalf("got %+v, %v", store, err)
	}
}

func TestAc70LiveWithNoKeyHasNoSealerAndSaysTheLiveStoreArrivesInRun2(t *testing.T) {
	store, err := memoryOf(serving{options: serveOptions{mode: engine.ModeLive}, env: envWith("")})
	if err != nil || store == nil || store.Driver != nil || store.Sealer != nil || len(store.Key) != 0 ||
		!strings.Contains(store.NoDriver, "the live store arrives in run 2") {
		t.Fatalf("got %+v, %v", store, err)
	}
}

func TestAc70LiveSealsAndDigestsWithTheKeysDerivedFromBAORIMEMORYKEY(t *testing.T) {
	root := bytes.Repeat([]byte{9}, 32)
	store, err := memoryOf(serving{options: serveOptions{mode: engine.ModeLive}, env: envWith(hex.EncodeToString(root))})
	if err != nil || store == nil || store.Driver != nil || store.Sealer == nil {
		t.Fatalf("got %+v, %v", store, err)
	}
	keys := memoryrules.Derive(root)
	if !bytes.Equal(store.Key, keys.Digest) {
		t.Fatal("the subject digest key is not the one derived from BAORI_MEMORY_KEY")
	}
	opensWithTheDerivedSealKey(t, store.Sealer, keys.Seal)
}

func TestAc70LiveRefusesABAORIMEMORYKEYThatIsNot32Bytes(t *testing.T) {
	if _, err := memoryOf(serving{options: serveOptions{mode: engine.ModeLive}, env: envWith("short")}); err == nil ||
		!strings.Contains(err.Error(), "BAORI_MEMORY_KEY is not 32 bytes") {
		t.Fatalf("a bad key gave %v", err)
	}
}

func opensWithTheDerivedSealKey(t *testing.T, sealer *memoryrules.Sealer, seal []byte) {
	t.Helper()
	key := mwire.Key{Tenant: memoryrules.DefaultTenant, Memory: "notes", SubjectKind: "customer", SubjectDigest: "d"}
	sealed, err := sealer.Seal(mwire.Body{Fields: map[string]any{"email": "ann@example.com"}}, key,
		map[string]bool{"email": true})
	if err != nil {
		t.Fatal(err)
	}
	opener, err := memoryrules.NewSealer(seal, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if opened, err := opener.Open(sealed, key); err != nil || opened.Fields["email"] != "ann@example.com" {
		t.Fatalf("the derived seal key did not open it: %v, %v", opened, err)
	}
}

func TestKnowledgeFakesSearchesFoldersOfTheProjectAndLiveHasNoDriverYet(t *testing.T) {
	if store := knowledgeOf(serving{options: serveOptions{mode: engine.ModeFakes}}); store == nil ||
		store.Folders == nil || store.Name != "fake" {
		t.Fatalf("got %+v", store)
	}
	if store := knowledgeOf(serving{options: serveOptions{mode: engine.ModeLive}}); store != nil {
		t.Fatalf("live got %+v", store)
	}
}

func TestAC58LiveKnowledgeSearchesTheKeptStoresKnowledgeTables(t *testing.T) {
	opened, err := embedded.Open(context.Background(), filepath.Join(t.TempDir(), "storage", "baori.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = opened.Close() }()
	held := &kept{Store: opened, knowledge: opened.Knowledge(embedded.Name), kind: embedded.Name}
	store := knowledgeOf(serving{options: serveOptions{mode: engine.ModeLive}, kept: held})
	if store == nil || store.Driver == nil || store.Name != embedded.Name || store.Folders != nil ||
		!store.Driver.Declare().Durable {
		t.Fatalf("live got %+v", store)
	}
	if none := knowledgeOf(serving{options: serveOptions{mode: engine.ModeLive}, kept: &kept{}}); none != nil {
		t.Fatalf("a kept store with no knowledge driver gave %+v", none)
	}
}

func TestAC45OnlyTheGuardsOwnModelConnectionsEmbedAndOnlyWhenAModelIsPinned(t *testing.T) {
	if meaningOf(nil) != nil || meaningOf(&engine.Models{Table: &models.Table{}}) != nil {
		t.Fatalf("a guard with no pinned embedding model searches by meaning")
	}
	caller, err := driverTable()[driverOpenAI](map[string]string{keySetting: "sk-canary"}, &http.Client{})
	if err != nil {
		t.Fatalf("building the openai connection: %v", err)
	}
	pinned := map[string]models.Embedding{"openai:text-embedding-3-small": {Connection: driverOpenAI, Dimensions: 1536}}
	meaning := meaningOf(&engine.Models{
		Table:   &models.Table{Embeddings: pinned},
		Callers: map[string]models.Caller{driverOpenAI: caller, "other": nil},
	})
	if meaning == nil || meaning.Embedders[driverOpenAI] == nil || len(meaning.Embedders) != 1 {
		t.Fatalf("the live meaning is %+v", meaning)
	}
}

func TestAC9OnlyTheGuardsOwnModelConnectionsShapeAndNoneInFakesMode(t *testing.T) {
	if shapingOf(nil) != nil || shapingOf(&engine.Models{}) != nil {
		t.Fatal("a guard with no model table shapes results")
	}
	table := &models.Table{}
	shaping := shapingOf(&engine.Models{Table: table, Callers: map[string]models.Caller{driverOpenAI: nil}})
	if shaping == nil || shaping.Table != table || len(shaping.Callers) != 1 {
		t.Fatalf("the live shaping is %+v", shaping)
	}
	parts, err := enginePartsOf(serving{options: serveOptions{mode: engine.ModeFakes}, env: func(string) string {
		return ""
	}}, nil)
	if err != nil || parts.knowledge == nil || parts.knowledge.Shaping != nil {
		t.Fatalf("fakes mode gave %+v (%v)", parts.knowledge, err)
	}
}
