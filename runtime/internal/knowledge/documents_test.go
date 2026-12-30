package knowledge_test

import (
	"context"
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
)

const oldDocument = "old.md"

// @obligation AC-23
// TestAC23APageTheSetNeverHeldIsNotReportedDeleted proves a source that says two pages are gone is reported for the
// one the set held alone, in the plan and in what was applied.
func TestAC23APageTheSetNeverHeldIsNotReportedDeleted(t *testing.T) {
	set, driver := policySet(""), fake.New()
	source := &listed{listing: knowledge.Listing{Incremental: true, Deleted: []string{"never-held.md", oldDocument}}}
	_, _, err := driver.StoreDocument(context.Background(), knowledge.Tenant, wire.Document{
		Set: set.Set, Source: source.Name(), Document: oldDocument, Version: "1",
		Passages: []wire.Passage{{Address: "old", Text: "Old."}},
	})
	if err != nil {
		t.Fatal(err)
	}
	planned, applied := syncWith(t, driver, set, source)
	if !slices.Equal(planned.Report.Deleted, []string{oldDocument}) || applied.Removed != 1 {
		t.Fatalf("the sync reported %v deleted and removed %d, want old.md alone", planned.Report.Deleted, applied.Removed)
	}
	again, _ := syncWith(t, driver, set, source)
	if len(again.Report.Deleted) != 0 {
		t.Errorf("a page already gone was reported deleted again: %v", again.Report.Deleted)
	}
}
