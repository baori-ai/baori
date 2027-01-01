package loop

import (
	"context"
	"fmt"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/engine/slice"
)

// DefaultLanes is how many items of a for each loop run at once on one server with no settings: the slice policy's.
const DefaultLanes = slice.DefaultLanes

// Body runs one item with the value the item before it left (a reduce) and gives the item's result. False stops the
// loop: the item failed, stopped or parked, and the engine keeps why.
type Body func(ctx context.Context, item Item, carried any) (any, bool)

// Loop is one loop to drive.
type Loop struct {
	Items Items
	Body  Body
	// InOrder marks a reduce, or any list walk that is not a for each: one lane, the carried value threaded through.
	InOrder bool
	// Lanes is how many items of a for each loop may run at once; below one counts as one. An in-order loop has one.
	Lanes int
	// LanesFor is asked before every page how many items of it may run at once, given how many items the loop still has
	// or below zero when its source does not say. Nil keeps Lanes for every page.
	LanesFor func(left int) int
	// Order gives the order the n items of one page start in their lanes; nil is item order. Results stay in item
	// order whatever it gives.
	Order func(n int) []int
	// Start is the carried value before the first item, or the one a checkpoint kept.
	Start any
	// Bookmark is where reading starts: empty for the start of the source, or the one a checkpoint kept.
	Bookmark string
	// Page is told after every page has run, with the bookmark after it and the item results of the page in order,
	// so a checkpoint can be written then. False hands the loop over: it stops there, to go on from that bookmark in
	// the next invocation. It may be nil.
	Page func(bookmark string, results []Result, carried any) bool
}

// Result is one item's result under its key.
type Result struct {
	Key   string
	Value any
}

// Outcome is where a loop got to: every item's result in source order, the last carried value, and whether it ran to
// the end. Err names a list that could not be read or keyed.
type Outcome struct {
	Results  []Result
	Carried  any
	Bookmark string
	Finished bool
	// HandedOver is a loop stopped after a page because its run goes on in the next invocation.
	HandedOver bool
	Err        error
}

// Run drives the loop to the end of its list, or to the first item that stops it. A for each loop runs up to its lanes
// at once and still gives its results in item order, so lanes give the result an in-order run gives. An in-order loop
// runs one item at a time, and reads the next page while the current one runs.
func Run(ctx context.Context, l Loop) Outcome {
	out := Outcome{Carried: l.Start, Bookmark: l.Bookmark}
	seen := map[string]bool{}
	next := fetch(ctx, l.Items, l.Bookmark)
	for {
		got := <-next
		if got.err == nil {
			got.err = unique(seen, got.page.Items)
		}
		if got.err != nil {
			out.Err = got.err
			return out
		}
		if !got.page.Done && l.InOrder {
			next = fetch(ctx, l.Items, got.page.Bookmark)
		}
		if !step(ctx, l, got.page, &out) || got.page.Done {
			return out
		}
		if !l.InOrder {
			next = fetch(ctx, l.Items, got.page.Bookmark)
		}
	}
}

// step runs one page into the outcome and tells it; false when an item stopped the loop.
func step(ctx context.Context, l Loop, page Page, out *Outcome) bool {
	if l.LanesFor != nil {
		l.Lanes = l.LanesFor(left(l.Items, page, out.Bookmark))
	}
	results, carried, ok := runPage(ctx, l, page.Items, out.Carried)
	out.Results = append(out.Results, results...)
	out.Carried = carried
	if !ok {
		return false
	}
	out.Bookmark = page.Bookmark
	out.Finished = page.Done
	if l.Page != nil && !l.Page(out.Bookmark, results, carried) && !page.Done {
		out.HandedOver = true
		return false
	}
	return true
}

// left is how many items a source has from a page on, or below zero when it does not say. A last page says it.
func left(items Items, page Page, bookmark string) int {
	if page.Done {
		return len(page.Items)
	}
	if sized, ok := items.(interface{ Left(bookmark string) int }); ok {
		return sized.Left(bookmark)
	}
	return -1
}

type fetched struct {
	page Page
	err  error
}

// fetch reads one page in the background, so an in-order loop has its next page ready (read-ahead of one page).
func fetch(ctx context.Context, items Items, bookmark string) <-chan fetched {
	ready := make(chan fetched, 1)
	go func() {
		page, err := items.Next(ctx, bookmark)
		ready <- fetched{page: page, err: err}
	}()
	return ready
}

func unique(seen map[string]bool, items []Item) error {
	for _, item := range items {
		if seen[item.Key] {
			return fmt.Errorf("%w: %s", ErrDuplicateKey, item.Key)
		}
		seen[item.Key] = true
	}
	return nil
}

// runPage runs the items of one page. It gives the results of the items that ran, in item order, up to the first that
// stopped the loop.
func runPage(ctx context.Context, l Loop, items []Item, carried any) ([]Result, any, bool) {
	if l.InOrder || l.Lanes <= 1 {
		return inOrder(ctx, l.Body, items, carried, l.InOrder)
	}
	return inLanes(ctx, l.Body, items, l.Lanes, l.Order)
}

func inOrder(ctx context.Context, body Body, items []Item, carried any, threads bool) ([]Result, any, bool) {
	results := make([]Result, 0, len(items))
	for _, item := range items {
		value, ok := body(ctx, item, carried)
		if !ok {
			return results, carried, false
		}
		results = append(results, Result{Key: item.Key, Value: value})
		if threads {
			carried = value
		}
	}
	return results, carried, true
}

// inLanes runs up to lanes items at once. Once an item stops the loop no new item starts; the ones running finish.
func inLanes(ctx context.Context, body Body, items []Item, lanes int, order func(n int) []int) ([]Result, any, bool) {
	values := make([]any, len(items))
	done := make([]bool, len(items))
	var mu sync.Mutex
	stopped := false
	slots := make(chan struct{}, lanes)
	var wg sync.WaitGroup
	for _, i := range startOrder(len(items), order) {
		slots <- struct{}{}
		mu.Lock()
		halt := stopped
		mu.Unlock()
		if halt {
			<-slots
			break
		}
		wg.Go(func() {
			defer func() { <-slots }()
			value, ok := body(ctx, items[i], nil)
			mu.Lock()
			defer mu.Unlock()
			values[i], done[i] = value, ok
			stopped = stopped || !ok
		})
	}
	wg.Wait()
	results := make([]Result, 0, len(items))
	for i, item := range items {
		if !done[i] {
			return results, nil, false
		}
		results = append(results, Result{Key: item.Key, Value: values[i]})
	}
	return results, nil, true
}

// startOrder is the order a page's items start in: the order given, or item order.
func startOrder(n int, order func(n int) []int) []int {
	if order != nil {
		return order(n)
	}
	in := make([]int, n)
	for i := range in {
		in[i] = i
	}
	return in
}
