package main

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/syncs"
	knowledgewire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
)

// synced plans and applies one sync of the handbook set, with no go-ahead, as baori knowledge:sync does on fakes.
func (b *fakesBench) synced(t *testing.T) syncs.Applied {
	t.Helper()
	ctx := context.Background()
	planned, err := b.service.Plan(ctx, librarySet)
	if err != nil {
		t.Fatalf("planning the sync: %v", err)
	}
	applied, err := b.service.Apply(ctx, librarySet, planned.Token, false)
	if err != nil {
		t.Fatalf("applying the sync: %v", err)
	}
	return applied
}

// kept is each document the store keeps for the library, by id, with its version.
func (b *fakesBench) kept(t *testing.T) map[string]string {
	t.Helper()
	refs, err := b.store.ListDocuments(context.Background(), knowledgewire.Scope{
		Tenant: knowledge.Tenant, Set: librarySet, Source: libraryPlace,
	})
	if err != nil {
		t.Fatalf("listing the kept documents: %v", err)
	}
	versions := map[string]string{}
	for _, ref := range refs {
		if _, twice := versions[ref.Document]; twice {
			t.Fatalf("the store keeps %s twice", ref.Document)
		}
		versions[ref.Document] = ref.Version
	}
	return versions
}

func sortedOf(names []string) []string {
	return slices.Sorted(slices.Values(names))
}

// @obligation AC-23
func TestAC23AFakesSyncOfALibraryNamesItsWordAndPDFFilesAsNotRead(t *testing.T) {
	bench := newFakesBench(t)
	report := bench.synced(t).Report
	notRead := []string{}
	for _, skip := range report.NotRead {
		notRead = append(notRead, skip.Name+": "+skip.Reason)
	}
	want := []string{"rota.docx: " + knowledge.NotReadReason, "supplier.pdf: " + knowledge.NotReadReason}
	if !reflect.DeepEqual(sortedOf(notRead), want) {
		t.Fatalf("not read %v, want %v", notRead, want)
	}
	if !reflect.DeepEqual(sortedOf(report.New), []string{expensesID, leaveID}) || len(bench.kept(t)) != 2 {
		t.Fatalf("new %v, kept %v: want the two Markdown files read in", report.New, bench.kept(t))
	}
}

// @obligation AC-21
func TestAC21AFakesReSyncReadsAChangedDocumentAgainAndKeepsOneSourcePerDocument(t *testing.T) {
	bench := newFakesBench(t)
	bench.synced(t)
	before := bench.kept(t)
	bench.library.change(leaveID, "# Leave policy\n\nStaff get 30 days of leave.\n")
	second := bench.synced(t)
	after := bench.kept(t)
	if !reflect.DeepEqual(second.Report.Changed, []string{leaveID}) || len(second.Report.New) != 0 {
		t.Fatalf("changed %v, new %v: want the leave policy changed", second.Report.Changed, second.Report.New)
	}
	leave, expenses := after[leaveID], after[expensesID]
	if len(after) != 2 || leave == before[leaveID] || expenses != before[expensesID] {
		t.Fatalf("kept %v after %v: want one source per document, the leave policy's new", after, before)
	}
}

// @obligation AC-22
func TestAC22AFakesReSyncRemovesADocumentRemovedFromTheLibrary(t *testing.T) {
	bench := newFakesBench(t)
	bench.synced(t)
	bench.library.remove(expensesID)
	second := bench.synced(t)
	kept := bench.kept(t)
	if !reflect.DeepEqual(second.Report.Deleted, []string{expensesID}) || second.Applied.Removed == 0 {
		t.Fatalf("deleted %v, removed %d: want the expenses policy removed", second.Report.Deleted, second.Applied.Removed)
	}
	if _, still := kept[expensesID]; still || len(kept) != 1 {
		t.Fatalf("kept %v: want the leave policy only", kept)
	}
}

// @obligation AC-26
func TestAC26AFakesSyncWhoseSourceToolIsWithdrawnFailsNamingTheConnectionAndChangesNothing(t *testing.T) {
	bench := newFakesBench(t)
	bench.synced(t)
	before := bench.kept(t)
	bench.library.withdrawn = true
	bench.library.change(leaveID, "# Leave policy\n\nStaff get 30 days of leave.\n")
	ctx := context.Background()
	planned, err := bench.service.Plan(ctx, librarySet)
	if err != nil {
		t.Fatalf("planning the sync: %v", err)
	}
	failed, err := bench.service.Apply(ctx, librarySet, planned.Token, false)
	if !errors.Is(err, knowledge.ErrNoSourceRead) || !strings.Contains(err.Error(), "(connection sharepoint: ") ||
		!strings.Contains(err.Error(), "access to the library was withdrawn") {
		t.Fatalf("applying gave %v: want the sync failed naming the sharepoint connection", err)
	}
	if failed.Applied.Documents != 0 || !reflect.DeepEqual(bench.kept(t), before) {
		t.Fatalf("documents %d, kept %v: want no update", failed.Applied.Documents, bench.kept(t))
	}
	bench.library.withdrawn = false
	if again := bench.synced(t).Report; !reflect.DeepEqual(again.Changed, []string{leaveID}) {
		t.Fatalf("after access came back the sync changed %v: want the change the failed sync missed", again.Changed)
	}
}

// @obligation AC-26
func TestRLbf60AFakesSyncCallsItsSourceToolsOnTheCurrentWorkerAndReachesNothingLive(t *testing.T) {
	bench := newFakesBench(t)
	bench.synced(t)
	tools := map[string]bool{}
	for _, req := range bench.library.asked {
		asked, _ := req.Input.(map[string]any)
		tool, _ := asked["tool"].(string)
		tools[tool] = true
		if req.Agent != "ask-the-handbook" || req.Path != "answer.library" || req.Attempt != 1 {
			t.Fatalf("the worker was asked %+v: want the set's knowledge step", req)
		}
	}
	if !tools["sharepoint/list-changes"] || !tools["sharepoint/download-file"] || len(tools) != 2 {
		t.Fatalf("the worker ran %v: want the library's two source tools", tools)
	}
	for _, address := range bench.library.dialled {
		if address != "http://new" {
			t.Fatalf("a call went to the worker at %s: want the current one", address)
		}
	}
}
