package fake_test

import (
	"context"
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
)

const (
	tenant = "default"
	set    = "policies"
	digest = "hmac-sha256:abc"
)

func doc(name, text, subject string) wire.Document {
	return wire.Document{
		Set: set, Source: "knowledge/policies", Document: name, Version: "v1", SubjectKind: "customer",
		SubjectDigest: subject, Passages: []wire.Passage{{Text: text, Address: name, Document: name}},
	}
}

func TestKnowledgeFakeStoresReplacesFindsByWordsAndCounts(t *testing.T) {
	ctx := context.Background()
	d := fake.New()
	if d.Declare().Durable || !d.Declare().Abilities.Words || d.Declare().Abilities.Meaning {
		t.Fatalf("declared %+v", d.Declare())
	}
	_, _, _ = d.StoreDocument(ctx, tenant, doc("a", "refund rules", ""))
	stored, replaced, _ := d.StoreDocument(ctx, tenant, doc("a", "refund rules again", ""))
	_, _, _ = d.StoreDocument(ctx, tenant, doc("b", "shipping", digest))
	_, _, _ = d.StoreDocument(ctx, "other", doc("c", "refund elsewhere", ""))
	if stored != 1 || replaced != 1 {
		t.Fatalf("stored %d and replaced %d", stored, replaced)
	}
	searchesAndCounts(t, d)
}

func searchesAndCounts(t *testing.T, d *fake.Driver) {
	t.Helper()
	ctx := context.Background()
	found, _ := d.SearchWords(ctx, wire.Search{Tenant: tenant, Set: set, Words: "Refund?", Limit: 5})
	if len(found) != 1 || found[0].Text != "refund rules again" {
		t.Fatalf("found %+v", found)
	}
	limited, _ := d.SearchWords(ctx, wire.Search{Tenant: tenant, Set: set, Words: "refund shipping", Limit: 1})
	filtered, _ := d.SearchWords(ctx, wire.Search{
		Tenant: tenant, Set: set, Words: "refund shipping", SubjectKind: "customer", SubjectDigest: digest,
	})
	if len(limited) != 1 || len(filtered) != 1 || filtered[0].Document != "b" {
		t.Fatalf("limited %+v, filtered %+v", limited, filtered)
	}
	if counted, _ := d.Count(ctx, wire.Scope{Tenant: tenant}); counted.Documents != 2 || counted.Passages != 2 {
		t.Fatalf("counted %+v", counted)
	}
}

func TestKnowledgeFakeDeletesByDocumentAndSubjectAndCannotSearchByMeaning(t *testing.T) {
	ctx := context.Background()
	d := fake.New()
	_, _, _ = d.StoreDocument(ctx, tenant, doc("a", "refund", ""))
	_, _, _ = d.StoreDocument(ctx, tenant, doc("b", "shipping", digest))
	if n, _ := d.DeleteSubject(ctx, tenant, "customer", digest); n != 1 {
		t.Fatalf("deleted %d", n)
	}
	if n, _ := d.DeleteDocument(ctx, wire.Scope{Tenant: tenant, Set: set, Source: "knowledge/policies"}, "a"); n != 1 {
		t.Fatalf("deleted %d", n)
	}
	if refs, _ := d.ListDocuments(ctx, wire.Scope{Tenant: tenant}); len(refs) != 0 {
		t.Fatalf("left %+v", refs)
	}
	if _, err := d.SearchMeaning(ctx, wire.Search{}); !errors.Is(err, fake.ErrNoMeaning) {
		t.Fatalf("got %v", err)
	}
}
