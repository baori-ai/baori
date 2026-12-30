package loop

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/engine/scope"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// The names an item's inner steps read beside the context before the loop.
const (
	NameItem    = "item"
	NameCarried = "carried"
)

// pageSize is how many items of a list in hand make one page.
const pageSize = 100

// Host is what a loop needs of the run it runs in: the step, the context before it, its path, its lanes and the
// running of one item's inner steps, which the engine does as it runs any group.
type Host struct {
	Step  *plan.Step
	Scope *scope.Scope
	Path  string
	Lanes int
	// LanesFor is asked before every page, as Loop.LanesFor is; nil keeps Lanes.
	LanesFor func(left int) int
	// Order gives the order a page's items start in their lanes, as Loop.Order does; nil is item order.
	Order func(n int) []int
	// PageSize caps how many items of a list in hand make one page; zero or less is 100.
	PageSize int
	// RunItem runs the loop's inner steps for one item under the prefix, on the item's own context; false when the
	// item failed, stopped or parked, which the engine keeps.
	RunItem func(ctx context.Context, prefix string, item *scope.Scope) bool
	// Source gives the loop's items when they come from a connector read tool, page by page; nil reads the list the
	// step names from the context.
	Source Items
	// Resume is where the loop's checkpoint left it; nil starts from the beginning of the list.
	Resume *Resume
	// Page is told after every page, as Loop.Page is, so a checkpoint can be written. It may be nil.
	Page func(bookmark string, results []Result, carried any) bool
	// Ended is told where the loop got to before its output is made. It may be nil.
	Ended func(Outcome)
}

// Resume is a checkpoint read back: the bookmark to read on from, the carried value and the results so far.
type Resume struct {
	Bookmark string
	Carried  any
	Results  []Result
}

// Drive goes through the loop's list and gives the loop's output: every item's inner results in source order for a
// for each, or the value the last item left for a reduce. Finished is false when an item stopped the loop.
func Drive(ctx context.Context, h Host) (output any, finished bool, err error) {
	items, err := h.items()
	if err != nil {
		return nil, false, fmt.Errorf("step %s: %w", h.Path, err)
	}
	inOrder := h.Step.Kind != plan.KindEach
	l := Loop{
		Items: items, Body: h.body(inOrder), InOrder: inOrder, Lanes: h.Lanes, LanesFor: h.LanesFor,
		Order: h.Order, Start: h.start(), Page: h.Page,
	}
	var before []Result
	if h.Resume != nil {
		l.Start, l.Bookmark, before = h.Resume.Carried, h.Resume.Bookmark, h.Resume.Results
	}
	out := Run(ctx, l)
	if h.Ended != nil {
		h.Ended(out)
	}
	if out.Err != nil {
		return nil, false, fmt.Errorf("step %s: %w", h.Path, out.Err)
	}
	out.Results = append(before, out.Results...)
	if inOrder {
		return out.Carried, out.Finished, nil
	}
	results := make([]any, len(out.Results))
	for i, result := range out.Results {
		results[i] = result.Value
	}
	return results, out.Finished, nil
}

// start is a reduce's carried value before the first item, from the plan.
// items gives the loop's source: the connector read tool's pages, else the list the step names from the context.
func (h Host) items() (Items, error) {
	if h.Source != nil {
		return h.Source, nil
	}
	var value any
	if len(h.Step.Reads) > 0 {
		value, _ = h.Scope.Lookup(h.Step.Reads[0])
	}
	size := pageSize
	if h.PageSize > 0 {
		size = min(size, h.PageSize)
	}
	return NewList(value, h.Step.ItemKey, size)
}

func (h Host) start() any {
	var start any
	if len(h.Step.Start) > 0 {
		_ = json.Unmarshal(h.Step.Start, &start)
	}
	return start
}

// body runs one item on a copy of the context holding the item, and a reduce's carried value, and gives what its
// inner steps left: all of them by key for a for each, the last one's for a reduce.
func (h Host) body(inOrder bool) Body {
	untrusted := h.Scope.ReadsUntrusted(h.Step.Reads)
	return func(ctx context.Context, item Item, carried any) (any, bool) {
		own := h.Scope.Child()
		own.Set(NameItem, item.Value, untrusted)
		if inOrder {
			own.Set(NameCarried, carried, false)
		}
		if !h.RunItem(ctx, h.Path+"/"+Segment(item.Key), own) {
			return nil, false
		}
		if inOrder {
			last, _ := own.Lookup(h.Step.Steps[len(h.Step.Steps)-1].ID)
			return last, true
		}
		left := map[string]any{}
		for i := range h.Step.Steps {
			left[h.Step.Steps[i].ID], _ = own.Lookup(h.Step.Steps[i].ID)
		}
		return left, true
	}
}
