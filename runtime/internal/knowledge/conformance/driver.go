// Package conformance is the knowledge suite of design section 6.11: ten checks any driver passes on the calls of
// knowledge: 1 with two bounds checks after them, and fifteen checks of the guard run once against the fake driver.
// Each check is a named subtest.
package conformance

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/suite"
)

// Harness makes the driver under test. Restart opens the same store again after the process stopped; it is nil for a
// driver that declares itself not durable.
type Harness struct {
	Fresh   func() wire.Driver
	Restart func(wire.Driver) wire.Driver
}

const (
	tenantA  = "tenant-a"
	tenantB  = "tenant-b"
	policies = "policies"
	contract = "contracts"
	kind     = "customer"
	internal = "internal"
)

func dayOf() time.Time {
	return time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
}

func passage(document, address, text string) wire.Passage {
	return wire.Passage{
		Text: text, Address: address, Document: document, Source: wire.PassageSource{Name: "Refund policy"},
		DataClass: internal, Date: dayOf(), Version: "v1", Untrusted: true,
	}
}

func documentOf(set, source, id, text string) wire.Document {
	return wire.Document{
		Set: set, Source: source, Document: id, Version: "v1",
		Passages: []wire.Passage{passage(id, id+"#1", text)},
	}
}

// learned gives a document and its passages a learned entry's learning block, which a driver stores as it is.
func learned(document wire.Document) wire.Document {
	block := func() *wire.Learning {
		return &wire.Learning{
			State: "waiting", Origin: "learned", Lesson: "L-01M80000000000000000000001",
			Evidence: []string{"three runs failed the same way"}, ApprovedBy: "ops-lead", EntryVersion: 1,
		}
	}
	document.Learning = block()
	for at := range document.Passages {
		document.Passages[at].Learning = block()
	}
	return document
}

func about(document wire.Document, digest string) wire.Document {
	document.SubjectKind, document.SubjectDigest = kind, digest
	return document
}

func stored(t suite.T, d wire.Driver, tenant string, documents ...wire.Document) {
	t.Helper()
	for _, document := range documents {
		if _, _, err := d.StoreDocument(context.Background(), tenant, document); err != nil {
			t.Fatalf("storeDocument: %v", err)
		}
	}
}

func words(t suite.T, d wire.Driver, tenant, set, asked, digest string) []wire.Passage {
	t.Helper()
	search := wire.Search{Tenant: tenant, Set: set, Words: asked, Limit: 50}
	if digest != "" {
		search.SubjectKind, search.SubjectDigest = kind, digest
	}
	found, err := d.SearchWords(context.Background(), search)
	if err != nil {
		t.Fatalf("searchWords: %v", err)
	}
	return found
}

// Driver runs the ten driver checks.
func Driver(t *testing.T, h Harness) {
	t.Helper()
	driverAll(suite.Of(t), h)
}

func driverAll(t suite.T, h Harness) {
	t.Helper()
	t.Run("1 what is stored comes back whole with address, source, data class and version", func(t suite.T) {
		whole(t, h.Fresh())
	})
	t.Run("2 a new version replaces the old passages and leaves nothing behind", func(t suite.T) {
		replaced(t, h.Fresh())
	})
	t.Run("3 delete document removes all its passages in its tenant only", func(t suite.T) {
		deleteDocument(t, h.Fresh())
	})
	t.Run("4 delete subject removes every document about it in its tenant only", func(t suite.T) {
		deleteSubject(t, h.Fresh())
	})
	t.Run("5 two tenants never see each other's passages in any search", func(t suite.T) { apart(t, h.Fresh()) })
	t.Run("6 search by words finds a passage holding the words and scores it", func(t suite.T) {
		scored(t, h.Fresh())
	})
	t.Run("7 a driver that does not declare search by meaning is never asked", func(t suite.T) {
		neverMeaning(t, h.Fresh())
	})
	t.Run("8 a subject filter returns only that subject's passages", func(t suite.T) { filtered(t, h.Fresh()) })
	t.Run("9 list and count are correct per set, per source and per tenant", func(t suite.T) {
		listed(t, h.Fresh())
	})
	t.Run("10 a durable driver keeps everything across a restart", func(t suite.T) { restarted(t, h) })
	t.Run("11 hostile search text neither fails nor widens the search", func(t suite.T) { hostile(t, h.Fresh()) })
	t.Run("12 a search gives at most the limit it is asked for", func(t suite.T) { limited(t, h.Fresh()) })
}

func whole(t suite.T, d wire.Driver) {
	t.Helper()
	document := learned(documentOf(policies, "folder", "refunds.md", "digital goods get a refund within 14 days"))
	stored(t, d, tenantA, document)
	found := words(t, d, tenantA, policies, "refund", "")
	if len(found) != 1 {
		t.Fatalf("found %d passages", len(found))
	}
	got := found[0]
	got.Score = nil
	if !reflect.DeepEqual(got, document.Passages[0]) {
		t.Fatalf("got %+v, want %+v", got, document.Passages[0])
	}
}

func replaced(t suite.T, d wire.Driver) {
	t.Helper()
	stored(t, d, tenantA, documentOf(policies, "folder", "refunds.md", "the old refund text"))
	newer := documentOf(policies, "folder", "refunds.md", "the new refund text")
	newer.Version = "v2"
	stored(t, d, tenantA, newer)
	counted, _ := d.Count(context.Background(), wire.Scope{Tenant: tenantA})
	if found := words(t, d, tenantA, policies, "old", ""); len(found) != 0 || counted.Passages != 1 {
		t.Fatalf("the old version left %d passages and %d in all", len(found), counted.Passages)
	}
}

func deleteDocument(t suite.T, d wire.Driver) {
	t.Helper()
	document := documentOf(policies, "folder", "refunds.md", "refund within 14 days")
	stored(t, d, tenantA, document)
	stored(t, d, tenantB, document)
	removed, err := d.DeleteDocument(context.Background(), wire.Scope{Tenant: tenantA, Set: policies}, "refunds.md")
	if err != nil || removed != 1 || len(words(t, d, tenantA, policies, "refund", "")) != 0 ||
		len(words(t, d, tenantB, policies, "refund", "")) != 1 {
		t.Fatalf("removed %d (%v), or the wrong tenant's", removed, err)
	}
}

func deleteSubject(t suite.T, d wire.Driver) {
	t.Helper()
	stored(t, d, tenantA, about(documentOf(contract, "drive", "c42.md", "refund contract"), "d42"),
		about(documentOf(contract, "drive", "c42b.md", "refund annex"), "d42"),
		about(documentOf(contract, "drive", "c43.md", "refund contract"), "d43"))
	stored(t, d, tenantB, about(documentOf(contract, "drive", "c42.md", "refund contract"), "d42"))
	if _, err := d.DeleteSubject(context.Background(), tenantA, kind, "d42"); err != nil {
		t.Fatal(err)
	}
	if left := words(t, d, tenantA, contract, "refund", ""); len(left) != 1 || left[0].Document != "c43.md" ||
		len(words(t, d, tenantB, contract, "refund", "")) != 1 {
		t.Fatalf("after delete subject tenant a holds %v", left)
	}
}

func apart(t suite.T, d wire.Driver) {
	t.Helper()
	stored(t, d, tenantA, documentOf(policies, "folder", "refunds.md", "refund within 14 days"))
	if found := words(t, d, tenantB, policies, "refund", ""); len(found) != 0 {
		t.Fatalf("tenant b found %d passages of tenant a", len(found))
	}
}

func scored(t suite.T, d wire.Driver) {
	t.Helper()
	stored(t, d, tenantA, documentOf(policies, "folder", "refunds.md", "digital goods get a refund"),
		documentOf(policies, "folder", "delivery.md", "orders ship in two days"))
	found := words(t, d, tenantA, policies, "refund digital", "")
	if len(found) != 1 || found[0].Document != "refunds.md" || found[0].Score == nil || *found[0].Score <= 0 {
		t.Fatalf("found %+v", found)
	}
}

// meaningless fails a test that asks it for a search by meaning.
type meaningless struct {
	wire.Driver
	t suite.T
}

func (m meaningless) SearchMeaning(context.Context, wire.Search) ([]wire.Passage, error) {
	m.t.Fatal("a driver that does not declare search by meaning was asked to search by meaning")
	return nil, nil
}

func neverMeaning(t suite.T, d wire.Driver) {
	t.Helper()
	if d.Declare().Abilities.Meaning {
		t.Skip("the driver declares search by meaning; its nearest passages are checked by its own suite")
	}
	stored(t, d, tenantA, documentOf(policies, "folder", "refunds.md", "refund within 14 days"))
	_, err := knowledge.Search(context.Background(), meaningless{Driver: d, t: t}, knowledge.Query{
		Set: policies, Question: "refund within 14 days",
	})
	if err != nil {
		t.Fatal(err)
	}
}

func filtered(t suite.T, d wire.Driver) {
	t.Helper()
	stored(t, d, tenantA, about(documentOf(contract, "drive", "c42.md", "refund contract"), "d42"),
		about(documentOf(contract, "drive", "c43.md", "refund contract"), "d43"))
	if found := words(t, d, tenantA, contract, "refund", "d42"); len(found) != 1 || found[0].Document != "c42.md" {
		t.Fatalf("the filter gave %+v", found)
	}
}

func listed(t suite.T, d wire.Driver) {
	t.Helper()
	stored(t, d, tenantA, documentOf(policies, "folder", "refunds.md", "refund"),
		documentOf(policies, "drive", "returns.md", "returns"), documentOf(contract, "drive", "c42.md", "contract"))
	stored(t, d, tenantB, documentOf(policies, "folder", "refunds.md", "refund"))
	ctx := context.Background()
	set, _ := d.ListDocuments(ctx, wire.Scope{Tenant: tenantA, Set: policies})
	source, _ := d.ListDocuments(ctx, wire.Scope{Tenant: tenantA, Source: "drive"})
	all, _ := d.Count(ctx, wire.Scope{Tenant: tenantA})
	other, _ := d.Count(ctx, wire.Scope{Tenant: tenantB})
	if len(set) != 2 || len(source) != 2 || all.Documents != 3 || all.Passages != 3 || other.Documents != 1 {
		t.Fatalf("set %d, source %d, tenant a %+v, tenant b %+v", len(set), len(source), all, other)
	}
}

func restarted(t suite.T, h Harness) {
	t.Helper()
	d := h.Fresh()
	skipUnlessDurable(t, d.Declare().Durable && h.Restart != nil)
	stored(t, d, tenantA, documentOf(policies, "folder", "refunds.md", "refund"))
	if found := words(t, h.Restart(d), tenantA, policies, "refund", ""); len(found) != 1 {
		t.Fatalf("after a restart %d passages are left", len(found))
	}
}

func skipUnlessDurable(t suite.T, durable bool) {
	t.Helper()
	if !durable {
		t.Skip("skipped: not durable")
	}
}
