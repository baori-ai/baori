// Package blocks reads a document a far side gives as a list of blocks, such as a Notion page, whole: it pages
// through each list by its cursor and reads the children of a block that has them, within the bounds of list calls
// per document and levels of blocks the connection's source declares, and names a document cut at either bound in
// the sync report, so the sync goes on.
package blocks

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// DefaultPace is the least time between two list calls, about three a second, so one large page cannot stall a sync
// or run into the far side's rate limit.
const DefaultPace = time.Second / 3

// pageKinds are the blocks whose children are another page or database, read as their own document, never as part of
// the page that holds them.
func pageKinds() []string {
	return []string{"child_page", "child_database"}
}

// Pager is a source caller that answers the read tool with every block of a document in reading order, each block
// followed by its children, and passes any other call through.
type Pager struct {
	Caller knowledge.SourceCaller
	Grant  string
	Read   connections.SourceRead
	// ID is the field of a listed block that holds its id.
	ID    string
	Pace  time.Duration
	Sleep func(ctx context.Context, wait time.Duration) error

	mu  sync.Mutex
	cut []knowledge.Skip
}

// Call reads one document whole within its bounds, or passes a call of another tool through.
func (p *Pager) Call(ctx context.Context, grant string, input map[string]any) (any, error) {
	if grant != p.Grant || p.Read.Pages == nil {
		return p.Caller.Call(ctx, grant, input)
	}
	id, _ := input[p.Read.ID].(string)
	bounded, budget := connector.WithBudget(ctx, p.Read.Pages.Calls)
	r := &reading{pager: p, input: input, budget: budget}
	listed, err := r.list(bounded, id, 1)
	if err != nil {
		return nil, err
	}
	if len(r.reasons) > 0 {
		p.mu.Lock()
		p.cut = append(p.cut, knowledge.Skip{Name: id, Reason: strings.Join(r.reasons, "; ")})
		p.mu.Unlock()
	}
	answer := map[string]any{p.body(): listed}
	if p.Read.Media != "" && r.media != nil {
		answer[p.Read.Media] = r.media
	}
	return answer, nil
}

// Cut gives the documents read in part since the last call, each with the bound it reached, and forgets them.
func (p *Pager) Cut() []knowledge.Skip {
	p.mu.Lock()
	defer p.mu.Unlock()
	cut := p.cut
	p.cut = nil
	return cut
}

func (p *Pager) body() string {
	if p.Read.Body != "" {
		return p.Read.Body
	}
	return "content"
}

func (p *Pager) wait(ctx context.Context) error {
	pace := p.Pace
	if pace == 0 {
		pace = DefaultPace
	}
	if p.Sleep != nil {
		return p.Sleep(ctx, pace)
	}
	timer := time.NewTimer(pace)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// reading is one document read: the calls made, the media its first answer states and the bounds it reached.
type reading struct {
	pager   *Pager
	input   map[string]any
	budget  *connector.Budget
	calls   int
	media   any
	reasons []string
	spent   bool
}

func (r *reading) reached(reason string) {
	if !slices.Contains(r.reasons, reason) {
		r.reasons = append(r.reasons, reason)
	}
}

func (r *reading) callsReached() {
	r.spent = true
	r.reached(fmt.Sprintf("read in part: the page reached its bound of %d block-list calls, so its later blocks "+
		"were not read", r.pager.Read.Pages.Calls))
}

// list reads every page of one block list from its first cursor, each block followed by its children.
func (r *reading) list(ctx context.Context, id string, level int) ([]any, error) {
	listed, cursor := []any{}, ""
	for !r.spent {
		answer, err := r.page(ctx, id, cursor)
		if errors.Is(err, connector.ErrBound) {
			r.callsReached()
			break
		}
		if err != nil {
			return nil, err
		}
		items, _ := answer[r.pager.body()].([]any)
		for _, item := range items {
			listed = append(listed, item)
			children, err := r.children(ctx, item, level)
			if err != nil {
				return nil, err
			}
			listed = append(listed, children...)
		}
		next, _ := answer[r.pager.Read.Pages.Next].(string)
		if next == "" || next == cursor {
			break
		}
		cursor = next
	}
	return listed, nil
}

// children reads the children of a block that has them, unless its level is the last one read or it holds another
// page.
func (r *reading) children(ctx context.Context, item any, level int) ([]any, error) {
	block, _ := item.(map[string]any)
	if has, _ := block[r.pager.Read.Pages.Children].(bool); !has || r.spent {
		return nil, nil
	}
	if kind, _ := block["type"].(string); slices.Contains(pageKinds(), kind) {
		return nil, nil
	}
	id, _ := block[r.pager.ID].(string)
	if id == "" {
		return nil, nil
	}
	if level >= r.pager.Read.Pages.Depth {
		r.reached(fmt.Sprintf("read in part: blocks nested deeper than %d levels were not read",
			r.pager.Read.Pages.Depth))
		return nil, nil
	}
	return r.list(ctx, id, level+1)
}

// page makes one list call, after the pace since the one before, or gives ErrBound when the budget is spent.
func (r *reading) page(ctx context.Context, id, cursor string) (map[string]any, error) {
	if r.budget.Left() == 0 {
		return nil, connector.ErrBound
	}
	if r.calls > 0 {
		if err := r.pager.wait(ctx); err != nil {
			return nil, err
		}
	}
	r.calls++
	input := map[string]any{}
	for key, value := range r.input {
		input[key] = value
	}
	input[r.pager.Read.ID] = id
	delete(input, r.pager.Read.Pages.Cursor)
	if cursor != "" {
		input[r.pager.Read.Pages.Cursor] = cursor
	}
	answer, err := r.pager.Caller.Call(ctx, r.pager.Grant, input)
	if err != nil {
		return nil, err
	}
	fields, _ := answer.(map[string]any)
	if r.media == nil && r.pager.Read.Media != "" {
		r.media = fields[r.pager.Read.Media]
	}
	return fields, nil
}

// Reader names the documents its pager cut in the listing of the source it reads, as read in part.
type Reader struct {
	knowledge.Reader
	Pager *Pager
}

// Read lists the source and adds each document cut at a bound to those not read whole.
func (r Reader) Read(ctx context.Context, set *plan.Step) (knowledge.Listing, error) {
	listing, err := r.Reader.Read(ctx, set)
	listing.NotRead = append(listing.NotRead, r.Pager.Cut()...)
	return listing, err
}

// ReadPage reads one page of the source and adds each document its pager cut at a bound to those not read whole. A
// source with no page read is read whole as one page.
func (r Reader) ReadPage(
	ctx context.Context, set *plan.Step, bookmark string,
) (knowledge.Listing, string, bool, error) {
	paged, ok := r.Reader.(knowledge.PageReader)
	if !ok {
		listing, err := r.Read(ctx, set)
		return listing, bookmark, true, err
	}
	listing, after, last, err := paged.ReadPage(ctx, set, bookmark)
	listing.NotRead = append(listing.NotRead, r.Pager.Cut()...)
	return listing, after, last, err
}

// KeepMarker keeps the marker of the source it reads, when that source keeps one.
func (r Reader) KeepMarker(ctx context.Context, set *plan.Step, marker string) error {
	if keeper, ok := r.Reader.(knowledge.MarkerKeeper); ok {
		return keeper.KeepMarker(ctx, set, marker)
	}
	return nil
}

// Wrap gives the reader of a connection source: one whose read tool pages its blocks reads each document whole
// within its bounds, and any other is read as it is.
func Wrap(source knowledge.Connection) knowledge.Reader {
	read := source.Ability.Read
	if read.Pages == nil {
		return source
	}
	pager := &Pager{
		Caller: source.Caller, Grant: source.Source.Connection + "/" + read.Tool, Read: read,
		ID: source.Ability.Changes.ID,
	}
	source.Caller = pager
	return Reader{Reader: source, Pager: pager}
}
