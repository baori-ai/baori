package conformance

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/engine/grant"
	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/memory"
	memoryfake "github.com/baori-ai/baori/runtime/internal/memory/fake"
	"github.com/baori-ai/baori/runtime/internal/memory/memorytest"
	"github.com/baori-ai/baori/runtime/internal/plan"
	storememory "github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/subjects"
	"github.com/baori-ai/baori/runtime/internal/suite"
)

const c42 = "c-42"

func subjectSet() *plan.Step {
	set := setOf()
	set.Set, set.ID, set.SubjectKind = contract, contract, kind
	return set
}

func eventShape(t suite.T, d wire.Driver) {
	t.Helper()
	s := &knowledgestep.Store{Driver: d, Name: d.Declare().Driver, Key: []byte("session key")}
	digest := memorytest.Digest(t, s.Key, kind, c42)
	stored(t, d, knowledge.Tenant, about(documentOf(contract, "drive", "c42.md", "the refund contract text"), digest))
	outcome, err := knowledgestep.Run(context.Background(), s, knowledgestep.Line{
		Step: subjectSet(), Question: "refund contract", Subject: c42,
	})
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(outcome.Value)
	text := string(data)
	if strings.Contains(text, "contract text") || strings.Contains(text, c42) || !strings.Contains(text, "c42.md#1") ||
		!strings.Contains(text, `"version":"v1"`) || !strings.Contains(text, digest) {
		t.Fatalf("knowledge.searched carries %s", text)
	}
}

func deletedAtSource(t suite.T, d wire.Driver) {
	t.Helper()
	folder := folderOf()
	s := storeOf(d, folder)
	if len(passagesOf(t, searched(t, s, setOf(), question))) == 0 {
		t.Fatal("the refund policy was not found before it was deleted")
	}
	delete(folder, refunds)
	synced, err := s.ReadIn(context.Background(), setOf())
	if err != nil || synced.Removed != 1 {
		t.Fatalf("reading in again removed %d (%v)", synced.Removed, err)
	}
	for _, each := range passagesOf(t, searched(t, s, setOf(), question)) {
		if each.Document == refunds {
			t.Fatalf("the deleted document is still found: %+v", each)
		}
	}
}

// pinned declares that the stored vectors were made with one embedding model.
type pinned struct {
	wire.Driver
	model string
}

func (p pinned) Declare() wire.Declaration {
	declared := p.Driver.Declare()
	declared.Embedding = &wire.Embedding{Model: p.model, Dimensions: 3}
	return declared
}

func changedModel(t suite.T, d wire.Driver) {
	t.Helper()
	set := setOf()
	set.Embedding = "voyage-3"
	_, err := knowledgestep.Run(context.Background(), storeOf(pinned{Driver: d, model: "voyage-2"}, folderOf()),
		knowledgestep.Line{Step: set, Question: question})
	if !errors.Is(err, knowledgestep.ErrEmbedding) || !strings.Contains(err.Error(), "plan a re-read") {
		t.Fatalf("a changed model gave %v", err)
	}
	searched(t, storeOf(pinned{Driver: d, model: "voyage-3"}, folderOf()), set, question)
}

func granted(t suite.T) {
	t.Helper()
	set := setOf()
	if err := grant.KnowledgeRefusal(&plan.Plan{Agent: "refund"}, set); !errors.Is(err, grant.ErrNotGranted) {
		t.Fatalf("a search with no grant gave %v", err)
	}
	write := setOf()
	write.Verb = "write"
	withBoth := &plan.Plan{Agent: "refund", Knowledge: []string{"policies:read", "policies:write"}}
	if err := grant.KnowledgeRefusal(withBoth, write); !errors.Is(err, grant.ErrNotGranted) {
		t.Fatalf("a write to a knowledge set gave %v", err)
	}
	if err := grant.KnowledgeRefusal(withBoth, set); err != nil {
		t.Fatalf("a granted search gave %v", err)
	}
}

func erased(t suite.T, d wire.Driver) {
	t.Helper()
	key, err := memory.SessionKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	digest := memorytest.Digest(t, key, kind, c42)
	stored(t, d, knowledge.Tenant, about(documentOf(contract, "drive", "c42.md", "refund contract"), digest),
		about(documentOf(contract, "drive", "c43.md", "refund contract"), "other"))
	service := &subjects.Service{
		Store: storememory.New(), Memory: &memorystep.Store{Driver: memoryfake.New(), Key: key},
		Knowledge: &knowledgestep.Store{Driver: d},
	}
	if _, err := service.Erase(context.Background(), subjects.Asked{Kind: kind, ID: c42}); err != nil {
		t.Fatal(err)
	}
	if left := words(t, d, knowledge.Tenant, contract, "refund", ""); len(left) != 1 || left[0].Document != "c43.md" {
		t.Fatalf("after erase the set holds %+v", left)
	}
}

func shapedByCode(t suite.T, s *knowledgestep.Store) {
	t.Helper()
	set := setOf()
	outcome := searched(t, s, set, question)
	passages := passagesOf(t, outcome)
	total := 0
	for _, each := range passages {
		total += knowledge.Size(each)
		if each.Source.Name == "" {
			t.Fatalf("passage %s lists no source", each.Address)
		}
	}
	if set.ModelShaping || len(passages) == 0 || total > knowledge.DefaultMaxKb*1024 || outcome.Value["shaped"] != nil {
		t.Fatalf("with shaping off the search gave %d passages in %d bytes and %v", len(passages), total, outcome.Value)
	}
}
