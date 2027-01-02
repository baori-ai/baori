package knowledge_test

import (
	"context"
	"slices"
	"strconv"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/loop"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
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

// turned is a source read a page at a time, whose bookmark is the number of the next page.
type turned struct{ pages []knowledge.Listing }

func (turned) Name() string { return "turned" }

func (s turned) Read(context.Context, *plan.Step) (knowledge.Listing, error) { return s.pages[0], nil }

func (s turned) ReadPage(_ context.Context, _ *plan.Step, mark string) (knowledge.Listing, string, bool, error) {
	at, _ := strconv.Atoi(mark)
	return s.pages[at], strconv.Itoa(at + 1), at+1 == len(s.pages), nil
}

// pageOf is a document of the turned source with three passages.
func pageOf(name, text string) wire.Document {
	return wire.Document{
		Set: policiesSet, Source: "turned", Document: name, Version: text,
		Passages: []wire.Passage{
			{Address: "1", Text: text + " one."}, {Address: "2", Text: text + " two."}, {Address: "3", Text: text + " three."},
		},
	}
}

// turnedOver is a driver that holds pages of the turned source already.
func turnedOver(t *testing.T, held ...string) wire.Driver {
	t.Helper()
	driver := fake.New()
	for _, name := range held {
		if _, _, err := driver.StoreDocument(t.Context(), knowledge.Tenant, pageOf(name, "Before")); err != nil {
			t.Fatal(err)
		}
	}
	return driver
}

// expectDeleted syncs and holds the three numbers of one sync to the same count: the report line's, the Synced line's
// and the audit value's.
func expectDeleted(t *testing.T, driver wire.Driver, want int, pages ...knowledge.Listing) {
	t.Helper()
	planned, applied := syncWith(t, driver, policySet(""), turned{pages: pages})
	audit := planned.Event(applied)["removed"]
	if len(planned.Report.Deleted) != want || applied.Removed != want || audit != want {
		t.Errorf("the report says %v deleted, the Synced line %d and the audit value %v, want %d in all three",
			planned.Report.Deleted, applied.Removed, audit, want)
	}
}

const (
	archivedPage = "archived.md"
	otherPage    = "other.md"
)

// AC-9: a page the set never held counts 0 in all three numbers, also when this sync only listed it as refused.
func TestAC9APageTheSetNeverHeldCountsNothingAlsoWhenItWasRefused(t *testing.T) {
	driver := turnedOver(t)
	expectDeleted(
		t, driver, 0,
		knowledge.Listing{Incremental: true, Refused: []knowledge.Skip{{Name: otherPage, Reason: "too large"}}},
		knowledge.Listing{Incremental: true, Deleted: []string{archivedPage, otherPage}},
	)
}

// AC-10: a held page of several passages that is archived counts as one page, and the next sync counts none.
func TestAC10AHeldPageOfSeveralPassagesIsDeletedOnce(t *testing.T) {
	for name, page := range map[string]knowledge.Listing{
		"the source names it":                        {Incremental: true, Deleted: []string{archivedPage}},
		"a whole listing leaves it out":              {},
		"a whole listing names it and leaves it out": {Deleted: []string{archivedPage}},
	} {
		t.Run(name, func(t *testing.T) {
			driver := turnedOver(t, archivedPage)
			expectDeleted(t, driver, 1, page)
			expectDeleted(t, driver, 0, page)
			if left := held(t, driver); len(left) != 0 {
				t.Errorf("the set still holds %v", left)
			}
		})
	}
}

// AC-11: a held page that two pages of the listing name as archived makes one loop item and counts 1.
func TestAC11APageNamedAsArchivedTwiceMakesOneItem(t *testing.T) {
	driver := turnedOver(t, archivedPage)
	twice := knowledge.Listing{Incremental: true, Deleted: []string{archivedPage, archivedPage}}
	expectDeleted(t, driver, 1, twice, twice)
}

// AC-12: of a held page and a new one, each listed and then archived within one sync, only the held one counts, and
// the set holds neither.
func TestAC12APageListedAndThenArchivedInOneSyncCountsOnlyWhenItWasHeld(t *testing.T) {
	driver := turnedOver(t, archivedPage)
	expectDeleted(
		t, driver, 1,
		knowledge.Listing{Incremental: true, Docs: []wire.Document{pageOf(archivedPage, "After"), pageOf(otherPage, "New")}},
		knowledge.Listing{Incremental: true, Deleted: []string{archivedPage, otherPage}},
	)
	if left := held(t, driver); len(left) != 0 {
		t.Errorf("the set still holds %v", left)
	}
}

// AC-12: a sync that goes on from a checkpoint still knows that it stored a page itself.
func TestAC12APageStoredBeforeACheckpointIsNotCountedAsHeldAfterIt(t *testing.T) {
	driver := turnedOver(t)
	source := turned{pages: []knowledge.Listing{
		{Incremental: true, Docs: []wire.Document{pageOf(otherPage, "New")}},
		{Incremental: true, Deleted: []string{otherPage}},
	}}
	var resume *loop.Resume
	first := knowledge.Resumed(driver, policySet(""), []knowledge.Reader{source}, nil)
	keep := func(mark string, done []loop.Result, _ any) bool {
		resume = &loop.Resume{Bookmark: mark, Results: done}
		return false
	}
	_, err := first.ApplyFrom(t.Context(), nil, knowledge.Progress{Page: keep})
	if err != nil || resume == nil {
		t.Fatalf("the first sync did not stop after its first page: %v", err)
	}
	second := knowledge.Resumed(driver, policySet(""), []knowledge.Reader{source}, nil)
	applied, err := second.ApplyFrom(t.Context(), nil, knowledge.Progress{Resume: resume})
	if err != nil || applied.Removed != 0 || len(held(t, driver)) != 0 {
		t.Errorf("the sync removed %d (%v) and holds %v, want 0 and nothing", applied.Removed, err, held(t, driver))
	}
}

// A page that is archived and listed again within one sync is stored again, though its text is the same.
func TestAPageTakenAwayAndListedAgainIsStoredAgain(t *testing.T) {
	driver := turnedOver(t, archivedPage)
	expectDeleted(
		t, driver, 1,
		knowledge.Listing{Incremental: true, Deleted: []string{archivedPage}},
		knowledge.Listing{Incremental: true, Docs: []wire.Document{pageOf(archivedPage, "Before")}},
	)
	if left := held(t, driver); len(left) != 1 {
		t.Errorf("the set holds %v, want the page again", left)
	}
}
