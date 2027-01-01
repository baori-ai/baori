package knowledge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/engine/loop"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// The kinds of one item of a sync's documents loop, as its result says.
const (
	ItemStored    = "stored"
	ItemUnchanged = "unchanged"
	ItemRefused   = "refused"
	ItemDeleted   = "deleted"
	ItemEnd       = "end"
	ItemFailed    = "failed"
)

// entry is one item of a sync's documents loop as read: what it is and, for a document to store, the document.
type entry struct {
	kind   string
	at     int
	source string
	name   string
	// held says the set held a deleted document before this sync, so its removal counts.
	held bool
	// fresh says a stored document is one the set did not hold before this sync.
	fresh bool
	doc   wire.Document
	embed bool
	// waits says the set holds this very text already, for search by words.
	waits  bool
	whole  bool
	marker string
	reason string
}

// Done is the result of one item of a sync, kept in the checkpoint book: counts and names only, never a passage text.
type Done struct {
	Kind       string `json:"kind"`
	At         int    `json:"at"`
	Source     string `json:"source,omitempty"`
	Document   string `json:"document,omitempty"`
	Passages   int    `json:"passages,omitempty"`
	Embedded   int    `json:"embedded,omitempty"`
	Waiting    int    `json:"waiting,omitempty"`
	OverBudget int    `json:"overBudget,omitempty"`
	// Removed counts documents and never their passages.
	Removed int `json:"removed,omitempty"`
	// New says the set did not hold the stored document before this sync.
	New    bool         `json:"new,omitempty"`
	Cost   *events.Cost `json:"cost,omitempty"`
	Whole  bool         `json:"whole,omitempty"`
	Marker string       `json:"marker,omitempty"`
}

// DoneOf reads an item result back: a Done as it is, or one a checkpoint kept as JSON.
func DoneOf(value any) Done {
	if done, ok := value.(Done); ok {
		return done
	}
	var done Done
	data, _ := json.Marshal(value)
	_ = json.Unmarshal(data, &done)
	return done
}

// Documents gives a sync's documents loop its items a page at a time from a bookmark: each source in turn, read page
// by page, each document one item keyed by its source and name, so a sync stopped part way reads on from the bookmark
// its checkpoint kept. A page read once is held, so the apply after a plan goes through the pages the plan read.
type Documents struct {
	driver  wire.Driver
	set     *plan.Step
	sources []Reader
	embeds  bool
	report  Report
	held    map[int]map[string]string
	listed  map[int]map[string]bool
	// fresh holds the documents this sync stored that the set did not hold before it, and dropped those it took away.
	fresh   map[string]bool
	dropped map[string]bool
	read    map[string]loop.Page
	tokens  int
}

func newDocuments(driver wire.Driver, set *plan.Step, sources []Reader, embeds bool) *Documents {
	return &Documents{
		driver: driver, set: set, sources: sources, embeds: embeds, report: Report{Set: set.Set},
		held: map[int]map[string]string{}, listed: map[int]map[string]bool{}, read: map[string]loop.Page{},
		fresh: map[string]bool{}, dropped: map[string]bool{},
	}
}

// keyOf names a document of a source, so two sources may hold one of the same name.
func keyOf(at int, document string) string { return strconv.Itoa(at) + "/" + document }

// goOn tells the documents what a sync did before its checkpoint, so one it made itself is not taken for one the set
// held before it.
func (d *Documents) goOn(before []Done) {
	for _, done := range before {
		if done.New {
			d.fresh[keyOf(done.At, done.Document)] = true
		}
	}
}

// Next gives the page of documents after the bookmark.
func (d *Documents) Next(ctx context.Context, bookmark string) (loop.Page, error) {
	if page, ok := d.read[bookmark]; ok {
		return page, nil
	}
	at, within, err := splitBookmark(bookmark)
	if err != nil {
		return loop.Page{}, err
	}
	if at >= len(d.sources) {
		return loop.Page{Bookmark: bookmark, Done: true}, nil
	}
	page, err := d.page(ctx, at, within)
	if err != nil {
		return loop.Page{}, err
	}
	d.read[bookmark] = page
	return page, nil
}

// page reads one page of one source and makes each document, refusal and deletion of a document the
// set holds an item; a source's last page ends
// with its end item, and a source that fails gives a failed item and the loop goes on to the next source.
func (d *Documents) page(ctx context.Context, at int, within string) (loop.Page, error) {
	source := d.sources[at]
	name := source.Name()
	listing, after, last, err := readPage(ctx, source, d.set, within)
	page := loop.Page{Bookmark: bookmarkOf(at, after)}
	if err != nil || last {
		page.Bookmark, page.Done = bookmarkOf(at+1, ""), at+1 == len(d.sources)
	}
	if err != nil {
		return d.failed(page, at, name, err), nil
	}
	held, err := d.versions(ctx, at, name)
	if err != nil {
		return page, err
	}
	d.report.NotRead = append(d.report.NotRead, listing.NotRead...)
	d.report.Refused = append(d.report.Refused, listing.Refused...)
	for _, skip := range listing.Refused {
		d.listed[at][skip.Name] = true
		page.Items = append(page.Items, loop.Item{Key: strconv.Itoa(at) + "!" + skip.Name, Value: entry{
			kind: ItemRefused, at: at, source: name, name: skip.Name,
		}})
	}
	for _, doc := range listing.Docs {
		d.listed[at][doc.Document] = true
		page.Items = append(page.Items, loop.Item{Key: keyOf(at, doc.Document), Value: d.sort(at, doc, held)})
	}
	page.Items = append(page.Items, d.gone(at, name, listing.Deleted)...)
	if last {
		page.Items = append(page.Items, d.end(at, name, listing, after, held))
	}
	return page, nil
}

// gone makes an item of each document the source says is gone, once for each: of those the set held before this sync,
// which are reported, and of those this sync stored itself, which only go again. One the set never held has nothing to
// delete.
func (d *Documents) gone(at int, name string, deleted []string) []loop.Item {
	var items []loop.Item
	for _, document := range deleted {
		key := keyOf(at, document)
		_, kept := d.held[at][document]
		if d.dropped[key] || !kept && !d.fresh[key] {
			continue
		}
		d.dropped[key], kept = true, kept && !d.fresh[key]
		if kept {
			d.report.Deleted = append(d.report.Deleted, document)
		}
		items = append(items, loop.Item{Key: strconv.Itoa(at) + "~" + document, Value: entry{
			kind: ItemDeleted, at: at, source: name, name: document, held: kept,
		}})
	}
	return items
}

// failed is the page of a source that could not be read: one failed item naming it, and the loop goes on to the next
// source, as a sync names a failed source and still reads the others.
func (d *Documents) failed(page loop.Page, at int, name string, failure error) loop.Page {
	d.report.Failed = append(d.report.Failed, Skip{Name: name, Reason: failure.Error()})
	page.Items = []loop.Item{{Key: strconv.Itoa(at) + "#", Value: entry{
		kind: ItemFailed, at: at, source: name, reason: failure.Error(),
	}}}
	return page
}

// end is a source's end item: whether it was a whole listing, whose kept documents not listed are deleted once the
// sync has gone through, and the marker kept for the next sync.
func (d *Documents) end(at int, name string, listing Listing, after string, held map[string]string) loop.Item {
	whole := !listing.Incremental
	if whole {
		for _, document := range slices.Sorted(maps.Keys(held)) {
			if !d.listed[at][document] && !d.dropped[keyOf(at, document)] {
				d.report.Deleted = append(d.report.Deleted, document)
			}
		}
	}
	return loop.Item{Key: strconv.Itoa(at), Value: entry{kind: ItemEnd, at: at, source: name, whole: whole, marker: after}}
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

// sort puts a listed document in the report as new, changed, waiting or unchanged, and gives its item.
func (d *Documents) sort(at int, doc wire.Document, held map[string]string) entry {
	d.flag(doc)
	was, kept := held[doc.Document]
	if d.dropped[keyOf(at, doc.Document)] {
		was = "" // Taken away earlier in this sync, so it is stored again even when its text is the same.
	}
	item := entry{kind: ItemStored, at: at, source: doc.Source, name: doc.Document, doc: doc, embed: d.embeds}
	switch {
	case !kept:
		item.fresh, d.fresh[keyOf(at, doc.Document)] = true, true
		d.report.New = append(d.report.New, doc.Document)
	case strings.TrimSuffix(was, wordsOnly) != doc.Version:
		d.report.Changed = append(d.report.Changed, doc.Document)
	case !d.embeds || was != doc.Version+wordsOnly:
		d.report.Unchanged++
		return entry{kind: ItemUnchanged, at: at, source: doc.Source, name: doc.Document}
	default:
		item.waits = true
		d.report.Waiting = append(d.report.Waiting, doc.Document)
	}
	if d.embeds {
		d.report.ToEmbed += len(doc.Passages)
		d.tokens += WorstTokens(textsOf(doc))
	}
	return item
}

func (d *Documents) flag(doc wire.Document) {
	text := strings.Builder{}
	for _, passage := range doc.Passages {
		text.WriteString(passage.Text + "\n")
	}
	if Unheaded(doc) {
		d.report.Unstructured = append(d.report.Unstructured, doc.Document)
	}
	if isPersonal(d.set) && d.set.PersonalEmbedding {
		d.report.Personal = append(d.report.Personal, Flag{Document: doc.Document, Kinds: []string{"a personal set"}})
		return
	}
	if kinds := personalIn(text.String()); len(kinds) > 0 && !isPersonal(d.set) {
		d.report.Personal = append(d.report.Personal, Flag{Document: doc.Document, Kinds: kinds})
	}
}

// handle runs one item: a document stored, embedded first when it may be, a document deleted at its source removed,
// and anything else only named in its result.
func (d *Documents) handle(ctx context.Context, embed Embedder, model string, item entry) (Done, error) {
	done := Done{Kind: item.kind, At: item.at, Source: item.source, Document: item.name}
	switch item.kind {
	case ItemStored:
		done.New = item.fresh
		return done, d.keep(ctx, embed, model, item, &done)
	case ItemDeleted:
		scope := wire.Scope{Tenant: Tenant, Set: d.set.Set, Source: item.source}
		if _, err := d.driver.DeleteDocument(ctx, scope, item.name); err != nil {
			return done, fmt.Errorf("the knowledge store could not remove %s: %w", item.name, err)
		}
		if item.held {
			done.Removed = 1
		}
	case ItemEnd:
		done.Whole, done.Marker = item.whole, item.marker
	}
	return done, nil
}

func (d *Documents) keep(ctx context.Context, embed Embedder, model string, item entry, done *Done) error {
	doc, stored := item.doc, item.doc
	done.Passages = len(doc.Passages)
	if item.embed {
		stored.Version += wordsOnly
		if embed == nil {
			done.Waiting = len(doc.Passages)
		} else {
			vectors, cost, err := embed(ctx, textsOf(doc))
			done.Cost = addCost(nil, cost)
			switch {
			case errors.Is(err, ErrOverBudget):
				done.Waiting, done.OverBudget = len(doc.Passages), len(doc.Passages)
			case err != nil:
				return fmt.Errorf("embedding %s: %w", doc.Document, err)
			default:
				stored.Version, stored.Vectors, stored.Model = doc.Version, vectors, model
				done.Embedded = len(doc.Passages)
			}
		}
	}
	if item.waits && done.Embedded == 0 {
		return nil
	}
	if _, _, err := d.driver.StoreDocument(ctx, Tenant, stored); err != nil {
		return fmt.Errorf("the knowledge store could not keep %s: %w", doc.Document, err)
	}
	return nil
}

// finish removes, for each source read as a whole listing, every kept document its items did not name, and keeps
// each source's marker for the next sync, and gives how many documents it removed. It runs once the loop went through
// its whole list.
func (d *Documents) finish(ctx context.Context, results []Done) (int, error) {
	named := map[int]map[string]bool{}
	for _, done := range results {
		if named[done.At] == nil {
			named[done.At] = map[string]bool{}
		}
		named[done.At][done.Document] = true
	}
	removed := 0
	for _, done := range results {
		if done.Kind != ItemEnd || done.At >= len(d.sources) {
			continue
		}
		n, err := d.removeUnnamed(ctx, done, named[done.At])
		removed += n
		if err != nil {
			return removed, err
		}
		if keeper, ok := d.sources[done.At].(MarkerKeeper); ok && done.Marker != "" {
			if err := keeper.KeepMarker(ctx, d.set, done.Marker); err != nil {
				return removed, err
			}
		}
	}
	return removed, nil
}

func (d *Documents) removeUnnamed(ctx context.Context, end Done, named map[string]bool) (int, error) {
	if !end.Whole {
		return 0, nil
	}
	scope := wire.Scope{Tenant: Tenant, Set: d.set.Set, Source: end.Source}
	refs, err := d.driver.ListDocuments(ctx, scope)
	if err != nil {
		return 0, fmt.Errorf("the knowledge store could not list %s: %w", end.Source, err)
	}
	removed := 0
	for _, ref := range refs {
		if named[ref.Document] {
			continue
		}
		if _, err := d.driver.DeleteDocument(ctx, scope, ref.Document); err != nil {
			return removed, fmt.Errorf("the knowledge store could not remove %s: %w", ref.Document, err)
		}
		removed++
	}
	return removed, nil
}
