package main

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/sealing"
	"github.com/baori-ai/baori/runtime/internal/engine"
	memoryrules "github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/fake"
	"github.com/baori-ai/baori/runtime/internal/memory/memorytest"
	mwire "github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
)

func envWith(value string) func(string) string {
	return func(string) string { return value }
}

func TestMemoryFakesKeepsMemoryForTheSessionUnderASessionKey(t *testing.T) {
	store, err := memoryOf(serving{options: serveOptions{Mode: engine.ModeFakes}, env: envWith("")})
	if err != nil || store == nil || store.Name != fake.Name || store.Real || store.Sealer == nil || len(store.Key) != 32 {
		t.Fatalf("got %+v, %v", store, err)
	}
}

func TestAc70LiveWithNoKeyHasNoSealerAndSaysTheLiveStoreArrivesInRun2(t *testing.T) {
	store, err := memoryOf(serving{options: serveOptions{Mode: engine.ModeLive}, env: envWith("")})
	if err != nil || store == nil || store.Driver != nil || store.Sealer != nil || len(store.Key) != 0 ||
		!strings.Contains(store.NoDriver, "the live store arrives in run 2") {
		t.Fatalf("got %+v, %v", store, err)
	}
}

// A live guard seals with the key stored under the key id its tag names (one material per key id), digests
// subjects with the key derived from BAORI_MEMORY_KEY, and still opens a value sealed before the tag under the
// derived sealing key.
func TestAc70LiveSealsUnderTheStoredMemoryKeyAndDigestsWithTheKeyDerivedFromBAORIMEMORYKEY(t *testing.T) {
	root := bytes.Repeat([]byte{9}, 32)
	store, err := memoryOf(serving{options: serveOptions{Mode: engine.ModeLive}, env: envWith(hex.EncodeToString(root))})
	if err != nil || store == nil || store.Driver != nil || store.Sealer == nil {
		t.Fatalf("got %+v, %v", store, err)
	}
	keys := memorytest.Derive(t, root)
	if !bytes.Equal(store.Key, keys.Digest) {
		t.Fatal("the subject digest key is not the one derived from BAORI_MEMORY_KEY")
	}
	sealed := sealedEmail(t, store.Sealer)
	if err := opensEmail(sealerOver(t, memoryrules.LiveKeyID, root), sealed); err != nil {
		t.Fatalf("the stored key %s did not open it: %v", memoryrules.LiveKeyID, err)
	}
	derived, err := memoryrules.NewSealer(keys.Seal, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if opensEmail(derived, sealed) == nil {
		t.Fatalf("the derived key opened a value tagged %s: two materials under one key id", memoryrules.LiveKeyID)
	}
	legacy := mwire.Body{Fields: map[string]any{emailField: legacyValue(t, keys.Seal, annEmail, emailAt(), emailField)}}
	legacy.Envelope.Sealed = []string{emailField}
	if err := opensEmail(store.Sealer, legacy); err != nil {
		t.Fatalf("a value sealed before the tag under the derived key gave %v", err)
	}
}

func TestAc70LiveRefusesABAORIMEMORYKEYThatIsNot32Bytes(t *testing.T) {
	if _, err := memoryOf(serving{options: serveOptions{Mode: engine.ModeLive}, env: envWith("short")}); err == nil ||
		!strings.Contains(err.Error(), "BAORI_MEMORY_KEY is not 32 bytes") {
		t.Fatalf("a bad key gave %v", err)
	}
}

const (
	emailField = "email"
	annEmail   = "ann@example.com"
)

// emailAt is where sealedEmail seals: a customer's notes.
func emailAt() mwire.Key {
	return mwire.Key{Tenant: memoryrules.DefaultTenant, Memory: "notes", SubjectKind: erasedKind, SubjectDigest: "d"}
}

func sealedEmail(t *testing.T, sealer *memoryrules.Sealer) mwire.Body {
	t.Helper()
	sealed, err := sealer.Seal(mwire.Body{Fields: map[string]any{emailField: annEmail}}, emailAt(),
		map[string]bool{emailField: true})
	if err != nil {
		t.Fatal(err)
	}
	return sealed
}

// opensEmail says whether a sealer opens the sealed email back to the address sealed.
func opensEmail(sealer *memoryrules.Sealer, sealed mwire.Body) error {
	opened, err := sealer.Open(sealed, emailAt())
	if err == nil && opened.Fields[emailField] != annEmail {
		err = errors.New("it opened to another value")
	}
	return err
}

// sealerOver is a sealer over the one stored key given: its bytes under its key id.
func sealerOver(t *testing.T, id cryptojob.KeyID, material []byte) *memoryrules.Sealer {
	t.Helper()
	key, err := sealing.NewKey(id, material)
	if err != nil {
		t.Fatal(err)
	}
	return memoryrules.NewKeyed(sealing.NewRing(key), rand.Reader)
}

// legacyValue seals a field the way the memory sealer did before the tag: nonce || AES-256-GCM, bound to the field.
func legacyValue(t *testing.T, key []byte, value any, at mwire.Key, field string) string {
	t.Helper()
	plain, _ := json.Marshal(value)
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	aead, _ := cipher.NewGCM(block)
	nonce := make([]byte, aead.NonceSize())
	_, _ = rand.Read(nonce)
	bound := []byte(strings.Join([]string{at.Tenant, at.Memory, at.SubjectDigest, field}, "\x00"))
	return base64.StdEncoding.EncodeToString(aead.Seal(nonce, nonce, plain, bound))
}

func TestKnowledgeFakesSearchesFoldersOfTheProjectAndLiveHasNoDriverYet(t *testing.T) {
	if store := knowledgeOf(serving{options: serveOptions{Mode: engine.ModeFakes}}); store == nil ||
		store.Folders == nil || store.Name != "fake" {
		t.Fatalf("got %+v", store)
	}
	if store := knowledgeOf(serving{options: serveOptions{Mode: engine.ModeLive}}); store != nil {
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
	store := knowledgeOf(serving{options: serveOptions{Mode: engine.ModeLive}, kept: held})
	if store == nil || store.Driver == nil || store.Name != embedded.Name || store.Folders != nil ||
		!store.Driver.Declare().Durable {
		t.Fatalf("live got %+v", store)
	}
	if none := knowledgeOf(serving{options: serveOptions{Mode: engine.ModeLive}, kept: &kept{}}); none != nil {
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
	parts, err := enginePartsOf(serving{options: serveOptions{Mode: engine.ModeFakes}, env: func(string) string {
		return ""
	}}, nil)
	if err != nil || parts.knowledge == nil || parts.knowledge.Shaping != nil {
		t.Fatalf("fakes mode gave %+v (%v)", parts.knowledge, err)
	}
}

// @obligation AC-27
// The erase reaches the subject under every memory key the key store keeps once the guard's cryptography started.
func TestAc27TheEraseDigestsTheSubjectUnderEveryKeyTheKeyStoreKeeps(t *testing.T) {
	if rotatedSubjects(serving{}) != nil {
		t.Fatal("a guard with no cryptography read the key store")
	}
	root := bytes.Repeat([]byte{9}, 32)
	s := serving{options: serveOptions{Mode: engine.ModeLive}, env: envWith(hex.EncodeToString(root))}
	if _, err := startCrypto(t.Context(), &s); err != nil {
		t.Fatal(err)
	}
	found, err := rotatedSubjects(s)(t.Context(), memoryrules.DefaultTenant, erasedKind, "ann")
	want := mwire.Subject{
		Tenant: memoryrules.DefaultTenant, SubjectKind: erasedKind,
		SubjectDigest: memorytest.Digest(t, memorytest.Derive(t, root).Digest, erasedKind, "ann"),
	}
	if err != nil || len(found) == 0 || found[0] != want {
		t.Fatalf("the key store gave %+v %v", found, err)
	}
}
