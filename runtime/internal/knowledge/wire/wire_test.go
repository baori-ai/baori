package wire_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/schema"
)

const (
	tenant   = "default"
	policies = "policies"
	folder   = "knowledge/policies"
	returns  = "returns.md"
)

func compiled(t *testing.T, ref string) *schema.Schema {
	t.Helper()
	s, err := schema.CompileWithFormats(ref, wire.Schema(), plan.ContractSchema(), wire.PassageSchema())
	if err != nil {
		t.Fatalf("compiling the knowledge wire schema: %v", err)
	}
	return s
}

func problemsOf(t *testing.T, s *schema.Schema, message any) []schema.Problem {
	t.Helper()
	data, err := json.Marshal(message)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var decoded any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return s.Validate(decoded)
}

func TestTheEmbeddedKnowledgeSchemasAreByteCopiesOfTheContracts(t *testing.T) {
	copies := map[string][]byte{
		"../../../../packages/contract/schema/knowledge-driver.json": wire.Schema(),
		"../../../../packages/contract/schema/passage.json":          wire.PassageSchema(),
	}
	for file, held := range copies {
		contract, err := os.ReadFile(filepath.Clean(file))
		if err != nil {
			t.Fatalf("reading the contract: %v", err)
		}
		if !bytes.Equal(contract, held) {
			t.Errorf("the copy of %s differs from the contract; run go generate ./internal/knowledge/wire", file)
		}
	}
}

func TestAc66TheGoWireHasTheSevenCallsOfTheContract(t *testing.T) {
	var doc struct {
		Defs map[string]struct {
			Enum []string `json:"enum"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(wire.Schema(), &doc); err != nil {
		t.Fatalf("reading the schema: %v", err)
	}
	if got := doc.Defs["knowledgeCall"].Enum; !slices.Equal(got, wire.Calls()) {
		t.Errorf("calls: the contract has %v, Go has %v", got, wire.Calls())
	}
}

func TestAc78AKnowledgeDriverOfAnotherVersionOrWithoutWordsIsRefused(t *testing.T) {
	words := wire.Abilities{Words: true}
	if err := wire.CheckDeclaration(wire.Declaration{Knowledge: 1, Driver: "fake", Abilities: words}); err != nil {
		t.Fatalf("knowledge: 1 with words must be accepted, got %v", err)
	}
	err := wire.CheckDeclaration(wire.Declaration{Knowledge: 3, Driver: "remote", Abilities: words})
	if !errors.Is(err, wire.ErrVersion) || !strings.Contains(err.Error(), "speaks knowledge: 3") {
		t.Errorf("got %v, want a sentence naming knowledge: 3", err)
	}
	err = wire.CheckDeclaration(wire.Declaration{Knowledge: 1, Driver: "vectors"})
	if err == nil || !strings.Contains(err.Error(), "does not search by words") {
		t.Errorf("got %v, want a refusal of a driver that does not search by words", err)
	}
}

func passage() wire.Passage {
	score := 0.8
	return wire.Passage{
		Text: "Shoes worn once can be returned.", Address: "Returns > Worn shoes", Document: returns,
		Source: wire.PassageSource{Name: folder}, DataClass: "public",
		Date: time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC), Version: "v1", Score: &score, Untrusted: true,
	}
}

const embedModel = "mistral:mistral-embed"

func requests() []wire.Request {
	document := wire.Document{
		Set: policies, Source: folder, Document: returns, Version: "v1", Passages: []wire.Passage{passage()},
	}
	scope := wire.Scope{Tenant: tenant, Set: policies, Source: folder}
	digest := "hmac-sha256:" + strings.Repeat("5e", 32)
	return []wire.Request{
		wire.StoreRequest(tenant, document),
		scope.DeleteRequest(returns),
		wire.SubjectRequest(tenant, "customer", digest),
		wire.Search{Tenant: tenant, Set: policies, Words: "worn shoes", Limit: 5}.Request(),
		wire.Search{
			Tenant: tenant, Set: policies, Vector: []float64{0.1}, Model: embedModel, Limit: 5,
			SubjectKind: "customer", SubjectDigest: digest,
		}.Request(),
		wire.StoreRequest(tenant, wire.Document{
			Set: policies, Source: folder, Document: returns, Version: "v1", Passages: []wire.Passage{passage()},
			Vectors: [][]float64{{0.1}}, Model: embedModel,
		}),
		scope.Request(wire.CallListDocuments),
		wire.Scope{Tenant: tenant}.Request(wire.CallCount),
	}
}

func answers() []wire.Answer {
	two, none := 2, 0
	ref := wire.DocumentRef{Set: policies, Source: folder, Document: returns, Version: "v1", Passages: 2}
	return []wire.Answer{
		{Knowledge: 1, Call: wire.CallStoreDocument, Stored: &two, Replaced: &none},
		{Knowledge: 1, Call: wire.CallDeleteDocument, Deleted: &two},
		{Knowledge: 1, Call: wire.CallSearchWords, Passages: []wire.Passage{passage()}},
		{Knowledge: 1, Call: wire.CallSearchMeaning, Passages: []wire.Passage{}},
		{Knowledge: 1, Call: wire.CallListDocuments, Documents: []wire.DocumentRef{ref}},
		{Knowledge: 1, Call: wire.CallSearchMeaning, Error: &wire.Failure{Reason: wire.ReasonUnsupported, Message: "no"}},
	}
}

func TestFr11EveryGoMessageOfTheKnowledgeWireMatchesTheContract(t *testing.T) {
	s := compiled(t, "")
	for _, request := range requests() {
		if got := problemsOf(t, s, request); len(got) != 0 {
			t.Errorf("request %s: %v", request.Call, got)
		}
	}
	for _, answer := range answers() {
		if got := problemsOf(t, s, answer); len(got) != 0 {
			t.Errorf("answer %s: %v", answer.Call, got)
		}
	}
	declared := wire.Declaration{
		Knowledge: 1, Driver: "fake", Abilities: wire.Abilities{Words: true},
		Embedding: &wire.Embedding{Model: "mistral:mistral-embed", Dimensions: 1024},
	}
	if got := problemsOf(t, s, declared); len(got) != 0 {
		t.Errorf("declaration: %v", got)
	}
	counted := map[string]any{"knowledge": 1, "call": wire.CallCount, "documents": 1, "passages": 2}
	if got := problemsOf(t, s, counted); len(got) != 0 {
		t.Errorf("count answer: %v", got)
	}
}

func TestFr10APassageThatIsNotMarkedUntrustedIsRefused(t *testing.T) {
	s := compiled(t, "https://baori.ai/schema/passage.json")
	if got := problemsOf(t, s, passage()); len(got) != 0 {
		t.Fatalf("a passage: %v", got)
	}
	trusted := passage()
	trusted.Untrusted = false
	if got := problemsOf(t, s, trusted); len(got) == 0 {
		t.Error("a passage marked trusted must be refused")
	}
}
