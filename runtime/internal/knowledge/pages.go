package knowledge

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// PageReader is a source read page by page from a bookmark (section 7, B11): each page gives its listing, the bookmark
// after it and whether it was the last, so a sync stopped part way reads on from its bookmark. An empty bookmark is the
// start. A Reader that is no PageReader is read whole, as one page.
type PageReader interface {
	Reader
	ReadPage(ctx context.Context, set *plan.Step, bookmark string) (Listing, string, bool, error)
}

// MarkerKeeper keeps a source's resume marker once the whole sync is applied, so a sync stopped before then reads the
// same changes again and nothing is missed.
type MarkerKeeper interface {
	KeepMarker(ctx context.Context, set *plan.Step, marker string) error
}

// FolderPage is how many files of a folder make one page.
const FolderPage = 100

// errPageFull ends a folder walk once a page holds FolderPage files.
var errPageFull = errors.New("the page is full")

// ReadPage lists up to FolderPage files after the bookmark, the path of the last file a page took, in the order the
// folder is walked. A refused folder is one page.
func (f Folder) ReadPage(_ context.Context, set *plan.Step, bookmark string) (Listing, string, bool, error) {
	var listing Listing
	if refused := f.refusal(set); refused != nil {
		listing.Refused = append(listing.Refused, *refused)
		return listing, "", true, nil
	}
	after, taken := bookmark, 0
	err := fs.WalkDir(f.FS, f.Source.Location, func(name string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return fmt.Errorf("the knowledge folder %s cannot be read: %w", f.Source.Location, err)
		case entry.IsDir():
			return skipBefore(name, bookmark)
		case bookmark != "" && walkOrder(name, bookmark) <= 0:
			return nil
		case taken == FolderPage:
			return errPageFull
		}
		f.take(set, name, entry, &listing)
		taken, after = taken+1, name
		return nil
	})
	if errors.Is(err, errPageFull) {
		return listing, after, false, nil
	}
	return listing, after, true, err
}

// skipBefore skips a folder the walk passed wholly before the bookmark.
func skipBefore(folder, bookmark string) error {
	if bookmark != "" && walkOrder(folder, bookmark) < 0 && !strings.HasPrefix(bookmark, folder+"/") {
		return fs.SkipDir
	}
	return nil
}

// walkOrder compares two paths in the order a folder is walked: name by name, a folder before what it holds.
func walkOrder(a, b string) int {
	left, right := strings.Split(a, "/"), strings.Split(b, "/")
	for i := range min(len(left), len(right)) {
		if c := strings.Compare(left[i], right[i]); c != 0 {
			return c
		}
	}
	return len(left) - len(right)
}

// bookmarkOf joins a source's place in the set and its own bookmark into the loop's bookmark.
func bookmarkOf(at int, within string) string {
	if at == 0 && within == "" {
		return ""
	}
	return strconv.Itoa(at) + "|" + within
}

func splitBookmark(bookmark string) (int, string, error) {
	if bookmark == "" {
		return 0, "", nil
	}
	head, within, _ := strings.Cut(bookmark, "|")
	at, err := strconv.Atoi(head)
	if err != nil || at < 0 {
		return 0, "", fmt.Errorf("the bookmark %q is not a place in the set's sources", bookmark)
	}
	return at, within, nil
}

func readPage(ctx context.Context, source Reader, set *plan.Step, within string) (Listing, string, bool, error) {
	if paged, ok := source.(PageReader); ok {
		return paged.ReadPage(ctx, set, within)
	}
	listing, err := source.Read(ctx, set)
	return listing, "", true, err
}

// versions gives the versions the store keeps of a source's documents, read once per source.
func (d *Documents) versions(ctx context.Context, at int, name string) (map[string]string, error) {
	if held, ok := d.held[at]; ok {
		return held, nil
	}
	refs, err := d.driver.ListDocuments(ctx, wire.Scope{Tenant: Tenant, Set: d.set.Set, Source: name})
	if err != nil {
		return nil, fmt.Errorf("the knowledge store could not list %s: %w", name, err)
	}
	held := make(map[string]string, len(refs))
	for _, ref := range refs {
		held[ref.Document] = ref.Version
	}
	d.held[at], d.listed[at] = held, map[string]bool{}
	return held, nil
}
