package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/store/conformance"
	"github.com/baori-ai/baori/runtime/internal/store/postgres"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
)

const (
	tenant   = "t1"
	policies = "policies"
)

func documentWith(name, text string, vector []float64) wire.Document {
	passage := wire.Passage{
		Text: text, Address: name, Document: name, Source: wire.PassageSource{Name: "folder"},
		DataClass: "internal", Date: time.Unix(0, 0).UTC(), Version: "v1", Untrusted: true,
	}
	document := wire.Document{
		Set: policies, Source: "folder", Document: name, Version: "v1",
		Passages: []wire.Passage{passage},
	}
	if vector != nil {
		document.Vectors = [][]float64{vector}
	}
	return document
}

func withMeaning(t *testing.T, want bool) *postgres.Store {
	t.Helper()
	s := open(t, schemaIn(t, server(t)))
	t.Cleanup(func() { _ = s.Close() })
	conformance.SkipUnless(t, s.Knowledge(postgres.Name).Declare().Abilities.Meaning == want,
		fmt.Sprintf("this server's vector extension is not as the check needs (meaning %v): %s", want, s.MeaningOff()))
	return s
}

func TestAC2Check7APostgresStoreWithVectorsGivesTheNearestPassagesFirst(t *testing.T) {
	d := withMeaning(t, true).Knowledge(postgres.Name)
	ctx := context.Background()
	for _, doc := range []wire.Document{
		documentWith("returns.md", "money back within 14 days", []float64{1, 0, 0}),
		documentWith("delivery.md", "parcels reach Belgium in 3 days", []float64{0, 1, 0}),
	} {
		if _, _, err := d.StoreDocument(ctx, tenant, doc); err != nil {
			t.Fatalf("storing %s: %v", doc.Document, err)
		}
	}
	found, err := d.SearchMeaning(ctx, wire.Search{Tenant: tenant, Set: policies, Vector: []float64{0.9, 0.1, 0}})
	if err != nil || len(found) != 2 || found[0].Document != "returns.md" || *found[0].Score <= *found[1].Score {
		t.Fatalf("the nearest passage did not come first: %+v (%v)", found, err)
	}
	other, err := d.SearchMeaning(ctx, wire.Search{Tenant: "t2", Set: policies, Vector: []float64{1, 0, 0}})
	if err != nil || len(other) != 0 {
		t.Fatalf("a search by meaning crossed tenants: %+v (%v)", other, err)
	}
}

func TestAC31AC33VectorsOfAnotherDimensionNeverMixIntoASet(t *testing.T) {
	d := withMeaning(t, true).Knowledge(postgres.Name)
	ctx := context.Background()
	returns := documentWith("returns.md", "money back", []float64{1, 0, 0})
	if _, _, err := d.StoreDocument(ctx, tenant, returns); err != nil {
		t.Fatalf("storing: %v", err)
	}
	_, _, err := d.StoreDocument(ctx, tenant, documentWith("delivery.md", "parcels", []float64{1, 0}))
	if !errors.Is(err, sqlstore.ErrMixedVectors) {
		t.Fatalf("a vector of another dimension was not refused: %v", err)
	}
	broken := documentWith("sizes.md", "sizes", []float64{1, 0, 0})
	broken.Vectors = append(broken.Vectors, []float64{0, 1, 0})
	if _, _, err := d.StoreDocument(ctx, tenant, broken); !errors.Is(err, sqlstore.ErrMixedVectors) {
		t.Fatalf("two vectors for one passage were not refused: %v", err)
	}
}

func TestAC37ErasingASubjectLeavesNoVectorRowOnPostgres(t *testing.T) {
	s := withMeaning(t, true)
	d := s.Knowledge(postgres.Name)
	ctx := context.Background()
	doc := documentWith("c42.md", "a note about one customer", []float64{1, 0, 0})
	doc.SubjectKind, doc.SubjectDigest = "customer", "hmac-sha256:abc"
	if _, _, err := d.StoreDocument(ctx, tenant, doc); err != nil {
		t.Fatalf("storing: %v", err)
	}
	if _, err := d.DeleteSubject(ctx, tenant, "customer", "hmac-sha256:abc"); err != nil {
		t.Fatalf("erasing: %v", err)
	}
	found, err := d.SearchMeaning(ctx, wire.Search{Tenant: tenant, Set: policies, Vector: []float64{1, 0, 0}})
	if err != nil || len(found) != 0 {
		t.Fatalf("an erased subject's passage came back by meaning: %+v (%v)", found, err)
	}
}

func TestAC3APostgresWithoutTheVectorExtensionDeclaresWordsOnlyAndSearchesByWords(t *testing.T) {
	s := withMeaning(t, false)
	d := s.Knowledge(postgres.Name)
	if !strings.Contains(s.MeaningOff(), "vector extension") || strings.Contains(s.MeaningOff(), "pw@") {
		t.Fatalf("the reason meaning is off is %q", s.MeaningOff())
	}
	ctx := context.Background()
	if _, _, err := d.StoreDocument(ctx, tenant, documentWith("returns.md", "money back", []float64{1, 0})); err != nil {
		t.Fatalf("storing: %v", err)
	}
	if _, err := d.SearchMeaning(ctx, wire.Search{Tenant: tenant, Set: policies, Vector: []float64{1, 0}}); err == nil {
		t.Fatalf("a words-only store answered a search by meaning")
	}
	found, err := d.SearchWords(ctx, wire.Search{Tenant: tenant, Set: policies, Words: "money"})
	if err != nil || len(found) != 1 {
		t.Fatalf("the search by words gave %+v (%v)", found, err)
	}
}

func TestAC31VectorsOfAnotherModelOfTheSameDimensionNeverMixIntoASetOnPostgres(t *testing.T) {
	d := withMeaning(t, true).Knowledge(postgres.Name)
	ctx := context.Background()
	returns := documentWith("returns.md", "money back", []float64{1, 0, 0})
	returns.Model = "openai:text-embedding-3-small"
	if _, _, err := d.StoreDocument(ctx, tenant, returns); err != nil {
		t.Fatalf("storing: %v", err)
	}
	delivery := documentWith("delivery.md", "parcels", []float64{0, 1, 0})
	delivery.Model = "mistral:mistral-embed"
	if _, _, err := d.StoreDocument(ctx, tenant, delivery); !errors.Is(err, sqlstore.ErrMixedVectors) {
		t.Fatalf("vectors of another model were not refused: %v", err)
	}
	asked := wire.Search{Tenant: tenant, Set: policies, Vector: []float64{1, 0, 0}, Model: delivery.Model}
	if _, err := d.SearchMeaning(ctx, asked); !errors.Is(err, sqlstore.ErrMixedVectors) {
		t.Fatalf("a question of another model was not refused: %v", err)
	}
	asked.Model = returns.Model
	if found, err := d.SearchMeaning(ctx, asked); err != nil || len(found) != 1 {
		t.Fatalf("a question of the set's model gave %+v (%v)", found, err)
	}
}
