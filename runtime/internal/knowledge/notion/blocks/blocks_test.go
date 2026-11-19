package blocks_test

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/notion/blocks"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

const (
	connection = "notion"
	pageID     = "page-long"
	readGrant  = connection + "/read-blocks"
	queryGrant = connection + "/query-database"
	blockID    = "block_id"
	cursorKey  = "start_cursor"
	typeKey    = "type"
	childFlag  = "has_children"
	resultsKey = "results"
	nextKey    = "next_cursor"
	helpSet    = "help"
	helpDB     = "help-db"
)

// fake is a Notion block list: each block id's list as its pages of blocks, every call counted and each attempt
// spent from the call's budget as the guard's source executor spends it.
type fake struct {
	lists map[string][][]any
	calls int
	fail  error
}

func (f *fake) Call(ctx context.Context, grant string, input map[string]any) (any, error) {
	if grant == queryGrant {
		return map[string]any{resultsKey: []any{map[string]any{"id": pageID, "archived": false}}}, nil
	}
	if !connector.Spend(ctx) {
		return nil, connector.ErrBound
	}
	f.calls++
	if f.fail != nil {
		return nil, f.fail
	}
	id, _ := input[blockID].(string)
	cursor, _ := input[cursorKey].(string)
	at, _ := strconv.Atoi(strings.TrimPrefix(cursor, "c"))
	list := f.lists[id]
	answer := map[string]any{typeKey: "block", resultsKey: []any{}, nextKey: nil}
	if at < len(list) {
		answer[resultsKey] = list[at]
	}
	if at+1 < len(list) {
		answer[nextKey] = "c" + strconv.Itoa(at+1)
	}
	return answer, nil
}

func paragraph(text string) map[string]any {
	return map[string]any{
		typeKey: "paragraph", "paragraph": map[string]any{"rich_text": []any{map[string]any{"plain_text": text}}},
	}
}

func parent(id, kind, text string) map[string]any {
	block := paragraph(text)
	block[typeKey], block[kind], block["id"], block[childFlag] = kind, block["paragraph"], id, true
	delete(block, "paragraph")
	return block
}

// longPage is a page of 150 top-level blocks, two list calls, whose first nested toggles each hold one paragraph
// read with one more call: 2 + nested calls in all.
func longPage(nested int) *fake {
	top := make([]any, 0, 150)
	lists := map[string][][]any{}
	for i := range 150 {
		if i < nested {
			id := fmt.Sprintf("toggle-%d", i)
			top = append(top, parent(id, "toggle", fmt.Sprintf("Question %d", i)))
			lists[id] = [][]any{{paragraph(fmt.Sprintf("Answer %d", i))}}
			continue
		}
		top = append(top, paragraph(fmt.Sprintf("Line %d", i)))
	}
	lists[pageID] = [][]any{top[:100], top[100:]}
	return &fake{lists: lists}
}

func ability() connections.Source {
	return connections.Source{
		Changes: connections.SourceChanges{
			Tool: "query-database", Marker: cursorKey, Next: nextKey, Items: resultsKey, ID: "id",
			Deleted: "archived", Location: "database_id", Full: true,
		},
		Read: connections.SourceRead{
			Tool: "read-blocks", ID: blockID, Body: resultsKey, Media: typeKey,
			Pages: &connections.SourcePages{
				Cursor: cursorKey, Next: nextKey, Children: childFlag, Calls: 50, Depth: 3,
			},
		},
	}
}

func read(t *testing.T, caller knowledge.SourceCaller, source connections.Source) (knowledge.Listing, []time.Duration) {
	t.Helper()
	set := &plan.Step{ID: helpSet, Kind: plan.KindKnowledge, Set: helpSet, Verb: plan.VerbSearch}
	place := plan.KnowledgeSource{Kind: plan.SourceConnection, Connection: connection, Location: helpDB}
	set.Sources = []plan.KnowledgeSource{place}
	reader := blocks.Wrap(knowledge.Connection{
		Source: place, Ability: source, Caller: caller, Markers: &knowledge.HeldMarkers{},
		Now: func() time.Time { return time.Unix(0, 0) },
	})
	var paced []time.Duration
	if wrapped, ok := reader.(blocks.Reader); ok {
		wrapped.Pager.Sleep = func(_ context.Context, wait time.Duration) error {
			paced = append(paced, wait)
			return nil
		}
	}
	listing, err := reader.Read(context.Background(), set)
	if err != nil {
		t.Fatal(err)
	}
	return listing, paced
}

func textOf(listing knowledge.Listing) string {
	var text strings.Builder
	for _, doc := range listing.Docs {
		for _, passage := range doc.Passages {
			text.WriteString(passage.Text + "\n")
		}
	}
	return text.String()
}

func TestTD01M7ASCM0GAC49APageNeedingExactlyFiftyCallsIsReadWholePastItsFirstHundredBlocks(t *testing.T) {
	page := longPage(48)
	listing, paced := read(t, page, ability())
	text := textOf(listing)
	if page.calls != 50 || len(listing.NotRead) != 0 || len(listing.Docs) != 1 {
		t.Fatalf("want 50 calls and the page read whole, got %d calls and %+v", page.calls, listing.NotRead)
	}
	for _, want := range []string{"Line 149", "Answer 0", "Answer 47", "Question 47"} {
		if !strings.Contains(text, want) {
			t.Fatalf("want %q read past the first hundred blocks and inside toggles", want)
		}
	}
	if len(paced) != 49 || paced[0] != blocks.DefaultPace {
		t.Fatalf("want each call after the first paced at about three a second, got %d waits", len(paced))
	}
}

func TestTD01M7ASCM0GAC49APageNeedingFiftyOneCallsIsCutAtFiftyAndNamedAndTheSyncGoesOn(t *testing.T) {
	page := longPage(49)
	listing, _ := read(t, page, ability())
	if page.calls != 50 || len(listing.Docs) != 1 {
		t.Fatalf("want 50 calls and the page kept, got %d calls and %d documents", page.calls, len(listing.Docs))
	}
	if len(listing.NotRead) != 1 || listing.NotRead[0].Name != pageID ||
		!strings.Contains(listing.NotRead[0].Reason, "bound of 50 block-list calls") {
		t.Fatalf("want the cut page named with its bound, got %+v", listing.NotRead)
	}
	if !strings.Contains(textOf(listing), "Answer 47") {
		t.Fatal("want what was read before the bound kept")
	}
}

func TestTD01M7ASCM0GAC49ANestingStopsAtDepthThreeAndIsNamed(t *testing.T) {
	lists := map[string][][]any{pageID: {{parent("l1", "toggle", "Level 1")}}}
	for level := 1; level <= 4; level++ {
		lists[fmt.Sprintf("l%d", level)] = [][]any{{parent(fmt.Sprintf("l%d", level+1), "toggle",
			fmt.Sprintf("Level %d", level+1))}}
	}
	lists["l0"] = [][]any{{parent("sub", "child_page", "Another page")}}
	lists[pageID][0] = append(lists[pageID][0], parent("sub", "child_page", "Sub page"), parent("", "toggle", "x"))
	page := &fake{lists: lists}
	listing, _ := read(t, page, ability())
	text := textOf(listing)
	if !strings.Contains(text, "Level 3") || strings.Contains(text, "Level 4") || page.calls != 3 {
		t.Fatalf("want three levels read in three calls, got %d calls and %q", page.calls, text)
	}
	if len(listing.NotRead) != 1 || !strings.Contains(listing.NotRead[0].Reason, "deeper than 3 levels") {
		t.Fatalf("want the page named as cut at its depth, got %+v", listing.NotRead)
	}
}

func TestTD01M7ASCM0GAC49AFailedListCallFailsTheSourceAndOtherSourcesReadAsTheyAre(t *testing.T) {
	refused := errors.New("connection notion: the far side answered 500")
	page := &fake{fail: refused}
	set := &plan.Step{ID: helpSet, Kind: plan.KindKnowledge, Set: helpSet, Verb: plan.VerbSearch}
	place := plan.KnowledgeSource{Kind: plan.SourceConnection, Connection: connection, Location: helpDB}
	reader := blocks.Wrap(knowledge.Connection{
		Source: place, Ability: ability(), Caller: page,
		Markers: &knowledge.HeldMarkers{},
	})
	if _, err := reader.Read(context.Background(), set); !errors.Is(err, refused) {
		t.Fatalf("want the failed call to fail the source, got %v", err)
	}
	plain := ability()
	plain.Read.Pages = nil
	if _, wrapped := blocks.Wrap(knowledge.Connection{Ability: plain}).(blocks.Reader); wrapped {
		t.Fatal("want a source that pages nothing read as it is")
	}
	pager := &blocks.Pager{Caller: page, Grant: readGrant, Read: ability().Read, Pace: time.Nanosecond}
	if _, err := pager.Call(context.Background(), queryGrant, nil); err != nil {
		t.Fatalf("want another tool passed through, got %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	two := longPage(0)
	pager = &blocks.Pager{Caller: two, Grant: readGrant, Read: ability().Read, Pace: time.Hour}
	if _, err := pager.Call(ctx, readGrant, map[string]any{blockID: pageID}); !errors.Is(err, context.Canceled) {
		t.Fatalf("want a stopped sync to end the paced wait, got %v", err)
	}
	pager = &blocks.Pager{Caller: longPage(0), Grant: readGrant, Read: connections.SourceRead{
		Tool: "read-blocks", ID: blockID, Pages: ability().Read.Pages,
	}, Pace: time.Nanosecond}
	if answer, err := pager.Call(context.Background(), readGrant, map[string]any{blockID: "none"}); err != nil ||
		answer.(map[string]any)["content"] == nil {
		t.Fatalf("want an empty list under the default body field, got %v %v", answer, err)
	}
}

// whole is a source with no page read and no marker.
type whole struct{}

func (whole) Name() string { return "whole" }

func (whole) Read(context.Context, *plan.Step) (knowledge.Listing, error) {
	return knowledge.Listing{NotRead: []knowledge.Skip{{Name: "a", Reason: "b"}}}, nil
}

func TestAC6AWrappedSourceIsReadPageByPageAndNamesWhatItsPagerCut(t *testing.T) {
	set := &plan.Step{ID: helpSet, Kind: plan.KindKnowledge, Set: helpSet, Verb: plan.VerbSearch}
	place := plan.KnowledgeSource{Kind: plan.SourceConnection, Connection: connection, Location: helpDB}
	reader := blocks.Wrap(knowledge.Connection{
		Source: place, Ability: ability(), Caller: longPage(49), Markers: &knowledge.HeldMarkers{},
		Now: func() time.Time { return time.Unix(0, 0) },
	}).(blocks.Reader)
	reader.Pager.Sleep = func(context.Context, time.Duration) error { return nil }
	listing, _, last, err := reader.ReadPage(context.Background(), set, "")
	if err != nil || !last || len(listing.Docs) != 1 || len(listing.NotRead) != 1 {
		t.Fatalf("want the one page read with the cut page named, got %+v last=%v (%v)", listing.NotRead, last, err)
	}
	if err := reader.KeepMarker(context.Background(), set, "m"); err != nil {
		t.Fatalf("a source that lists everything keeps no marker, got %v", err)
	}
	readsWholeAsOnePage(t, set)
}

// readsWholeAsOnePage checks a wrapped source with no page read gives one page and keeps no marker.
func readsWholeAsOnePage(t *testing.T, set *plan.Step) {
	t.Helper()
	plain := blocks.Reader{Reader: whole{}, Pager: &blocks.Pager{}}
	listing, after, last, err := plain.ReadPage(context.Background(), set, "b")
	if err != nil || !last || after != "b" || len(listing.NotRead) != 1 {
		t.Fatalf("a source with no page read is one page, got %+v %q %v (%v)", listing, after, last, err)
	}
	if err := plain.KeepMarker(context.Background(), set, "m"); err != nil {
		t.Fatalf("a source that keeps no marker keeps none, got %v", err)
	}
}
