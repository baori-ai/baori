package applytest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/hooks"
	kwire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/learning/apply/applytest"
	memwire "github.com/baori-ai/baori/runtime/internal/memory/wire"
)

const (
	tenant = "acme"
	set    = "policies"
)

func ref(id string) hooks.EntryRef {
	return hooks.EntryRef{Tenant: tenant, Family: hooks.FamilyKnowledge, Set: set, Entry: id}
}

func doc(id, text string) kwire.Document {
	return kwire.Document{Set: set, Document: id, Passages: []kwire.Passage{{Text: text}}}
}

func expect(t *testing.T, ok bool, format string, args ...any) {
	t.Helper()
	if !ok {
		t.Errorf(format, args...)
	}
}

func readable(t *testing.T, l *applytest.Layer, words string) int {
	t.Helper()
	found, err := l.SearchMeaning(context.Background(), kwire.Search{Tenant: tenant, Set: set, Words: words})
	if err != nil {
		t.Fatal(err)
	}
	return len(found)
}

func expectSwitchedOff(t *testing.T, l *applytest.Layer) {
	t.Helper()
	ctx := context.Background()
	if _, err := l.SwitchOff(ctx, ref("refunds"), "dana"); err != nil {
		t.Fatal(err)
	}
	entries, _ := l.Entries(ctx, tenant, set)
	learned, _, _ := l.Learned(ctx, tenant, set, "", 0)
	expect(t, len(entries) == 1 && !entries[0].Learned, "after switch off the set holds %+v", entries)
	expect(t, len(learned) == 1 && learned[0].Version == 3, "after switch off learned is %+v", learned)
}

// TestTheLayerKeepsVersionsWithUndoAndHidesWaitingEntries walks a learned entry through its versions.
func TestTheLayerKeepsVersionsWithUndoAndHidesWaitingEntries(t *testing.T) {
	l, ctx := applytest.New(), context.Background()
	l.Connect(tenant, set, "terms", "owned by people")
	waiting := hooks.Provenance{Origin: hooks.OriginLearned, State: hooks.StateWaiting}
	if _, err := l.StoreLearned(ctx, tenant, doc("refunds", "fourteen days"), waiting); err != nil {
		t.Fatal(err)
	}
	_, err := l.Undo(ctx, ref("refunds"), "x")
	expect(t, errors.Is(err, hooks.ErrFirstVersion), "a first version was undone: %v", err)
	expect(t, readable(t, l, "days") == 0, "a waiting entry was read")
	v, err := l.Approve(ctx, ref("refunds"), "dana")
	expect(t, err == nil && v.Provenance.ApprovedBy == "dana", "approve gave %+v %v", v, err)
	expect(t, readable(t, l, "days") == 1, "an approved entry was not read")
	expectSwitchedOff(t, l)
	undone, err := l.Undo(ctx, ref("refunds"), "dana")
	expect(t, err == nil && undone.UndoOf == 3, "undo gave %+v %v", undone, err)
	expect(t, undone.Provenance.State == hooks.StateApproved, "undo restored %+v", undone.Provenance)
	expect(t, len(l.Versions(ref("refunds"))) == 4 && l.Versions(ref("none")) == nil, "the versions are not kept")
}

// TestConnectedDocumentsAndMissingEntriesAreRefused holds what the layer never does.
func TestConnectedDocumentsAndMissingEntriesAreRefused(t *testing.T) {
	l, ctx := applytest.New(), context.Background()
	l.Connect(tenant, set, "terms", "owned by people")
	if _, err := l.StoreLearned(ctx, tenant, doc("terms", "x"), hooks.Provenance{}); !errors.Is(err, hooks.ErrConflict) {
		t.Errorf("a connected document was learned over: %v", err)
	}
	for _, id := range []string{"terms", "none"} {
		if _, err := l.Approve(ctx, ref(id), "x"); !errors.Is(err, hooks.ErrNoEntry) {
			t.Errorf("approve of %s gave %v", id, err)
		}
		if _, err := l.Undo(ctx, ref(id), "x"); !errors.Is(err, hooks.ErrNoEntry) {
			t.Errorf("undo of %s gave %v", id, err)
		}
	}
	l.FailStore["fail"] = true
	_, err := l.StoreLearned(ctx, tenant, doc("fail", "x"), hooks.Provenance{})
	if !errors.Is(err, applytest.ErrWriteFailed) {
		t.Errorf("a store chosen to fail gave %v", err)
	}
}

// TestMemoryRecordsAreKeptByVersion puts, reads and conflicts a memory record.
func TestMemoryRecordsAreKeptByVersion(t *testing.T) {
	l, ctx := applytest.New(), context.Background()
	key := memwire.Key{Tenant: tenant, Memory: "customers", SubjectKind: "customer", SubjectDigest: "d"}
	if _, found, _ := l.Get(ctx, key); found {
		t.Error("an empty layer gave a record")
	}
	put := memwire.Put{Key: key, Body: memwire.Body{Fields: map[string]any{"a": "b"}}}
	if got, err := l.Put(ctx, put, hooks.Provenance{}); err != nil || got.Outcome != memwire.OutcomeStored {
		t.Fatalf("put gave %+v %v", got, err)
	}
	if got, _ := l.Put(ctx, put, hooks.Provenance{}); got.Outcome != memwire.OutcomeConflict || got.Version != 1 {
		t.Errorf("a stale put gave %+v", got)
	}
	if record, found, _ := l.Get(ctx, key); !found || record.Body.Fields["a"] != "b" || record.Version != 1 {
		t.Errorf("get gave %+v", record)
	}
	l.FailStore[hooks.MemoryEntry("customers", "customer", "d")] = true
	if _, err := l.Put(ctx, put, hooks.Provenance{}); !errors.Is(err, applytest.ErrWriteFailed) {
		t.Errorf("a put chosen to fail gave %v", err)
	}
}
