package knowledge_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/loop"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// largeFolder is a folder of n Markdown files, some in nested folders and one beside a folder of the same stem, so
// the walk order is not plain string order.
func largeFolder(n int) fstest.MapFS {
	fsys := fstest.MapFS{}
	at := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	for i := range n {
		name := fmt.Sprintf("%s/d%02d/doc%04d.md", policyFolder, i%7, i)
		if i%5 == 0 {
			name = fmt.Sprintf("%s/doc%04d.md", policyFolder, i)
		}
		text := fmt.Sprintf("# Policy %d\n\n## Part\n\nRule number %d holds.\n", i, i)
		fsys[name] = &fstest.MapFile{Data: []byte(text), ModTime: at}
	}
	beside := []byte("# Beside\n\n## Part\n\nBeside the folder.\n")
	fsys[policyFolder+"/d00.md"] = &fstest.MapFile{Data: beside, ModTime: at}
	return fsys
}

func TestAC6AFolderIsReadPageByPageFromABookmarkInTheOrderItIsWalked(t *testing.T) {
	fsys := largeFolder(250)
	folder := knowledge.Folder{FS: fsys, Source: plan.KnowledgeSource{Kind: plan.SourceFolder, Location: policyFolder}}
	whole, err := folder.Read(context.Background(), policySet(""))
	if err != nil {
		t.Fatal(err)
	}
	paged, bookmarks := readPaged(t, folder)
	if len(bookmarks) != 3 {
		t.Fatalf("251 files read in %d pages, want 3", len(bookmarks))
	}
	if !slices.Equal(paged, names(whole.Docs)) {
		t.Fatalf("the pages give the files in another order than the walk:\n%v\n%v", paged[:5], names(whole.Docs)[:5])
	}
	again, _, _, err := folder.ReadPage(context.Background(), policySet(""), bookmarks[0])
	if err != nil || !slices.Equal(names(again.Docs), paged[knowledge.FolderPage:2*knowledge.FolderPage]) {
		t.Fatalf("reading from the first bookmark again gave another page (%v)", err)
	}
}

// readPaged reads a folder page by page from the start and gives the files in page order and each page's bookmark.
func readPaged(t *testing.T, folder knowledge.Folder) ([]string, []string) {
	t.Helper()
	var paged []string
	bookmarks := []string{}
	for bookmark, pages := "", 0; ; pages++ {
		listing, after, last, err := folder.ReadPage(context.Background(), policySet(""), bookmark)
		if err != nil || pages > 10 {
			t.Fatalf("page %d: %v", pages, err)
		}
		if !last && len(listing.Docs) != knowledge.FolderPage {
			t.Fatalf("a page before the last holds %d files, want %d", len(listing.Docs), knowledge.FolderPage)
		}
		paged = append(paged, names(listing.Docs)...)
		bookmarks = append(bookmarks, after)
		if last {
			return paged, bookmarks
		}
		bookmark = after
	}
}

func TestAC6AFolderThatLeavesTheAppIsRefusedAsOnePage(t *testing.T) {
	folder := knowledge.Folder{FS: largeFolder(1), Source: plan.KnowledgeSource{Kind: plan.SourceFolder, Location: "../x"}}
	listing, _, last, err := folder.ReadPage(context.Background(), policySet(""), "")
	if err != nil || !last || len(listing.Refused) != 1 {
		t.Fatalf("a folder leaving the app gave %+v last=%v (%v)", listing, last, err)
	}
	gone := plan.KnowledgeSource{Kind: plan.SourceFolder, Location: "gone"}
	missing := knowledge.Folder{FS: fstest.MapFS{}, Source: gone}
	if _, _, _, err := missing.ReadPage(context.Background(), policySet(""), ""); err == nil {
		t.Fatal("a folder that is not there must fail its page")
	}
}

func names(docs []wire.Document) []string {
	out := make([]string, len(docs))
	for i, doc := range docs {
		out[i] = doc.Document
	}
	return out
}

// countingDriver counts each document's writes and, once told, stops the sync at a write as a dying guard does.
type countingDriver struct {
	wire.Driver
	mu     sync.Mutex
	writes map[string]int
	stopAt int
	stop   context.CancelFunc
	n      int
}

func (c *countingDriver) StoreDocument(ctx context.Context, tenant string, doc wire.Document) (int, int, error) {
	c.mu.Lock()
	c.n++
	if c.stopAt > 0 && c.n == c.stopAt {
		c.mu.Unlock()
		c.stop()
		return 0, 0, context.Canceled
	}
	c.writes[doc.Document]++
	c.mu.Unlock()
	return c.Driver.StoreDocument(ctx, tenant, doc)
}

func held(t *testing.T, driver wire.Driver) map[string]string {
	t.Helper()
	refs, err := driver.ListDocuments(context.Background(), wire.Scope{Tenant: knowledge.Tenant, Set: policiesSet})
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, ref := range refs {
		out[ref.Document] = ref.Version
	}
	return out
}

func TestAC6ASyncInterruptedPartWayResumesFromItsBookmarkWithTheSameKnowledgeAndNoDocumentWrittenTwice(t *testing.T) {
	fsys := largeFolder(1200)
	set := policySet("")
	sources := []knowledge.Reader{knowledge.Folder{FS: fsys, Source: set.Sources[0]}}
	whole := syncedWhole(t, set, sources)
	ctx, stop := context.WithCancel(context.Background())
	driver := &countingDriver{Driver: fake.New(), writes: map[string]int{}, stopAt: 700, stop: stop}
	var kept loop.Saved
	batches := (&loop.Batches{
		Every: time.Hour, Cap: loop.BatchCap, Now: func() time.Time { return time.Unix(0, 0) },
		Write: func(saved loop.Saved) error { kept = saved; return nil },
	}).Begin()
	first, err := knowledge.Plan(ctx, driver, set, sources, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := first.ApplyFrom(ctx, nil, knowledge.Progress{Page: batches.Page}); !errors.Is(err, context.Canceled) {
		t.Fatalf("the interrupted sync gave %v", err)
	}
	if kept.Count < loop.BatchCap || kept.Bookmark == "" {
		t.Fatalf("no checkpoint was kept before the stop: %+v", kept.Count)
	}
	driver.stopAt = 0
	resumed := knowledge.Resumed(driver, set, sources, nil)
	applied, err := resumed.ApplyFrom(context.Background(), nil, knowledge.Progress{
		Resume: &loop.Resume{Bookmark: kept.Bookmark, Results: kept.Results},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := held(t, driver), held(t, whole); !mapsEqual(got, want) {
		t.Fatalf("the resumed sync keeps %d documents, the whole one %d", len(got), len(want))
	}
	writtenOnce(t, driver.writes)
	if len(driver.writes) != 1201 || applied.Outcome != knowledge.OutcomeSynced {
		t.Fatalf("wrote %d documents, outcome %s", len(driver.writes), applied.Outcome)
	}
}

// syncedWhole syncs the sources in one go, uninterrupted, as the knowledge a resumed sync must match.
func syncedWhole(t *testing.T, set *plan.Step, sources []knowledge.Reader) wire.Driver {
	t.Helper()
	whole := fake.New()
	planned, err := knowledge.Plan(context.Background(), whole, set, sources, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := planned.Apply(context.Background(), whole, nil); err != nil {
		t.Fatal(err)
	}
	return whole
}

func writtenOnce(t *testing.T, writes map[string]int) {
	t.Helper()
	for name, n := range writes {
		if n != 1 {
			t.Errorf("document %s was written %d times", name, n)
		}
	}
}

func mapsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for key, value := range a {
		if b[key] != value {
			return false
		}
	}
	return true
}

func TestAC6AResumedResultsReadBackFromJSONCountAsTheyDid(t *testing.T) {
	done := knowledge.DoneOf(map[string]any{"kind": knowledge.ItemStored, "passages": float64(3), "waiting": float64(3)})
	if done.Kind != knowledge.ItemStored || done.Passages != 3 || done.Waiting != 3 {
		t.Fatalf("a kept result read back as %+v", done)
	}
}

// faultDriver fails listing after a number of lists, and every delete, when told.
type faultDriver struct {
	wire.Driver
	listsLeft int
	deletes   bool
}

func (f *faultDriver) ListDocuments(ctx context.Context, scope wire.Scope) ([]wire.DocumentRef, error) {
	if f.listsLeft == 0 {
		return nil, errors.New("the store is down")
	}
	f.listsLeft--
	return f.Driver.ListDocuments(ctx, scope)
}

func (f *faultDriver) DeleteDocument(ctx context.Context, scope wire.Scope, document string) (int, error) {
	if f.deletes {
		return 0, errors.New("the store refused the delete")
	}
	return f.Driver.DeleteDocument(ctx, scope, document)
}

// listed is a source read whole, as a reader with no page read is, that lists what changed and keeps a marker.
type listed struct {
	listing Listing
	keepErr error
	kept    string
}

type Listing = knowledge.Listing

// pagedListed is the same source read as one page that gives a marker after it.
type pagedListed struct{ *listed }

func (p pagedListed) ReadPage(context.Context, *plan.Step, string) (knowledge.Listing, string, bool, error) {
	return p.listing, "m1", true, nil
}

func (l *listed) Name() string { return "listed" }

func (l *listed) Read(context.Context, *plan.Step) (knowledge.Listing, error) { return l.listing, nil }

func (l *listed) KeepMarker(_ context.Context, _ *plan.Step, marker string) error {
	l.kept = marker
	return l.keepErr
}

func TestAC6ASyncLoopFailsVisiblyOnABadBookmarkAStoreThatIsDownAndARefusedDelete(t *testing.T) {
	set := policySet("")
	folder := []knowledge.Reader{knowledge.Folder{FS: largeFolder(3), Source: set.Sources[0]}}
	resumed := knowledge.Resumed(fake.New(), set, folder, nil)
	if _, err := resumed.ApplyFrom(context.Background(), nil, knowledge.Progress{
		Resume: &loop.Resume{Bookmark: "not a place"},
	}); err == nil {
		t.Fatal("a bookmark that is no place in the sources must fail the sync")
	}
	if _, err := knowledge.Plan(context.Background(), &faultDriver{Driver: fake.New()}, set, folder, nil); err == nil {
		t.Fatal("a store that cannot list must fail the plan")
	}
	driver := &faultDriver{Driver: fake.New(), listsLeft: 1}
	planned, err := knowledge.Plan(context.Background(), driver, set, folder, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := planned.Apply(context.Background(), driver, nil); err == nil {
		t.Fatal("a store that cannot list at the end must fail the sync")
	}
	gone := &listed{listing: knowledge.Listing{Incremental: true, Deleted: []string{oldDocument}}}
	kept := fake.New()
	for _, source := range []string{policyFolder, gone.Name()} {
		_, _, _ = kept.StoreDocument(context.Background(), knowledge.Tenant, wire.Document{
			Set: set.Set, Source: source, Document: oldDocument, Version: "1",
			Passages: []wire.Passage{{Address: "old", Text: "Old."}},
		})
	}
	refusing := &faultDriver{Driver: kept, listsLeft: -1, deletes: true}
	planned, _ = knowledge.Plan(context.Background(), refusing, set, folder, nil)
	if _, err := planned.Apply(context.Background(), refusing, nil); err == nil {
		t.Fatal("a delete the store refuses must fail the sync")
	}
	planned, _ = knowledge.Plan(context.Background(), refusing, set, []knowledge.Reader{gone}, nil)
	if _, err := planned.Apply(context.Background(), refusing, nil); err == nil {
		t.Fatal("a deletion at the source the store refuses must fail the sync")
	}
}

func TestAC6ASourceReadWholeIsOnePageAndItsMarkerIsKeptOnlyOnceTheSyncWentThrough(t *testing.T) {
	set := policySet("")
	source := &listed{listing: knowledge.Listing{Incremental: true}, keepErr: errors.New("no room for the marker")}
	planned, err := knowledge.Plan(context.Background(), fake.New(), set, []knowledge.Reader{source}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := planned.Apply(context.Background(), fake.New(), nil); err != nil || source.kept != "" {
		t.Fatalf("a source read whole has no bookmark to keep, kept %q (%v)", source.kept, err)
	}
	planned, _ = knowledge.Plan(context.Background(), fake.New(), set, []knowledge.Reader{pagedListed{source}}, nil)
	if _, err := planned.Apply(context.Background(), fake.New(), nil); err == nil || source.kept != "m1" {
		t.Fatalf("a marker that cannot be kept must fail the sync, kept %q (%v)", source.kept, err)
	}
}

func TestAC6AnEmbeddingThatFailsStopsTheSyncNamingTheDocument(t *testing.T) {
	set := policySet("")
	driver := &meaningful{Driver: fake.New()}
	folder := []knowledge.Reader{knowledge.Folder{FS: largeFolder(2), Source: set.Sources[0]}}
	planned, err := knowledge.Plan(context.Background(), driver, set, folder, pricing())
	if err != nil {
		t.Fatal(err)
	}
	failing := func(context.Context, []string) ([][]float64, *events.Cost, error) {
		return nil, nil, errors.New("the model is down")
	}
	if _, err := planned.Apply(context.Background(), driver, failing); err == nil {
		t.Fatal("an embedding that fails must stop the sync")
	}
}
