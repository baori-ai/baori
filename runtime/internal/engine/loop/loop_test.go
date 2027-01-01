package loop_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/loop"
)

const sku = "sku"

func numbers(n int) []any {
	values := make([]any, n)
	for i := range values {
		values[i] = map[string]any{sku: fmt.Sprintf("s%d", i), "n": float64(i)}
	}
	return values
}

func list(t *testing.T, values []any, key string, size int) *loop.List {
	t.Helper()
	l, err := loop.NewList(values, key, size)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// counter records how many bodies run at once and the most it saw.
type counter struct {
	now, most atomic.Int32
}

func (c *counter) body(work func(item loop.Item, carried any) any) loop.Body {
	return func(_ context.Context, item loop.Item, carried any) (any, bool) {
		running := c.now.Add(1)
		for {
			most := c.most.Load()
			if running <= most || c.most.CompareAndSwap(most, running) {
				break
			}
		}
		<-time.After(time.Millisecond)
		defer c.now.Add(-1)
		return work(item, carried), true
	}
}

func double(item loop.Item, _ any) any {
	fields, _ := item.Value.(map[string]any)
	n, _ := fields["n"].(float64)
	return n * 2
}

func TestAc22AnEachLoopWithNoSettingsRunsAtMostFourAtOnceAndTwoForTwoItems(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for _, tc := range []struct{ items, want int32 }{{10, 4}, {2, 2}} {
			c := &counter{}
			out := loop.Run(context.Background(), loop.Loop{
				Items: list(t, numbers(int(tc.items)), "", 100), Body: c.body(double), Lanes: loop.DefaultLanes,
			})
			if !out.Finished || len(out.Results) != int(tc.items) {
				t.Fatalf("%d items: got %+v", tc.items, out)
			}
			if c.most.Load() > tc.want || c.most.Load() < 2 {
				t.Errorf("%d items: at most %d at once, want 2 to %d", tc.items, c.most.Load(), tc.want)
			}
		}
	})
}

func TestAc21AReduceNeverRunsTwoItemsAtOnceAndThreadsTheCarriedValue(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := &counter{}
		add := func(item loop.Item, carried any) any {
			total, _ := carried.(float64)
			return total + double(item, nil).(float64)
		}
		out := loop.Run(context.Background(), loop.Loop{
			Items: list(t, numbers(25), "", 4), Body: c.body(add), InOrder: true, Lanes: 8, Start: 0.0,
		})
		if c.most.Load() != 1 {
			t.Errorf("a reduce ran %d items at once", c.most.Load())
		}
		if out.Carried != 600.0 || !out.Finished || out.Bookmark != "25" {
			t.Errorf("got carried %v, finished %v, bookmark %q", out.Carried, out.Finished, out.Bookmark)
		}
	})
}

func TestAc21AnEachInLanesGivesTheResultAnInOrderRunGives(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		values := numbers(203)
		run := func(lanes int) []loop.Result {
			return loop.Run(context.Background(), loop.Loop{
				Items: list(t, values, sku, 7), Body: (&counter{}).body(double), Lanes: lanes,
			}).Results
		}
		inOrder, lanes := run(1), run(loop.DefaultLanes)
		if !slices.Equal(inOrder, lanes) || len(lanes) != 203 || lanes[202].Key != "s202" {
			t.Errorf("lanes differ from the in-order result: %d against %d", len(lanes), len(inOrder))
		}
	})
}

func TestAc3ADuplicateItemKeyStopsTheLoopWithANamedError(t *testing.T) {
	values := []any{map[string]any{sku: "a"}, map[string]any{sku: "b"}, map[string]any{sku: "a"}}
	ran := 0
	out := loop.Run(context.Background(), loop.Loop{
		Items: list(t, values, sku, 2), Body: func(context.Context, loop.Item, any) (any, bool) { ran++; return nil, true },
	})
	if !errors.Is(out.Err, loop.ErrDuplicateKey) || out.Err.Error() != "two items of the list have the same key: a" {
		t.Errorf("got %v", out.Err)
	}
	if ran != 2 || out.Finished {
		t.Errorf("the first page runs and the loop stops: ran %d, finished %v", ran, out.Finished)
	}
}

func TestAc2AnEmptyListFinishesAtOnceAndANilListIsEmpty(t *testing.T) {
	for _, value := range []any{[]any{}, nil} {
		out := loop.Run(context.Background(), loop.Loop{Items: list(t, toList(value), "", 500), Start: "s", InOrder: true})
		if !out.Finished || len(out.Results) != 0 || out.Carried != "s" {
			t.Errorf("%v: got %+v", value, out)
		}
	}
}

func toList(value any) []any {
	values, _ := value.([]any)
	return values
}

func TestALoopStopsAtTheFirstItemThatStopsItInOrderAndInLanes(t *testing.T) {
	stopAt := func(_ context.Context, item loop.Item, _ any) (any, bool) { return item.Key, item.Key != "3" }
	for _, lanes := range []int{1, 4} {
		out := loop.Run(context.Background(), loop.Loop{Items: list(t, numbers(10), "", 100), Body: stopAt, Lanes: lanes})
		if out.Finished || len(out.Results) != 3 || out.Bookmark != "" {
			t.Errorf("lanes %d: got %d results, finished %v, bookmark %q", lanes, len(out.Results), out.Finished, out.Bookmark)
		}
	}
}

func TestAc1ALoopResumesFromABookmarkAndTellsEveryPage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var mu sync.Mutex
		var pages []string
		out := loop.Run(context.Background(), loop.Loop{
			Items: list(t, numbers(10), "", 3), Body: (&counter{}).body(double), Bookmark: "6", InOrder: true,
			Page: func(bookmark string, results []loop.Result, _ any) bool {
				mu.Lock()
				defer mu.Unlock()
				pages = append(pages, fmt.Sprintf("%s:%d", bookmark, len(results)))
				return true
			},
		})
		if !slices.Equal(pages, []string{"9:3", "10:1"}) || len(out.Results) != 4 || out.Results[0].Key != "6" {
			t.Errorf("got pages %v and %d results", pages, len(out.Results))
		}
	})
}

func TestTheListRefusesWhatIsNotAListABadBookmarkAndAnItemWithNoKey(t *testing.T) {
	if _, err := loop.NewList(map[string]any{}, "", 1); !errors.Is(err, loop.ErrNotAList) {
		t.Errorf("a map is not a list: %v", err)
	}
	l := list(t, numbers(2), "", 0)
	if _, err := l.Next(context.Background(), "x"); err == nil {
		t.Error("a bookmark that is not a position must be refused")
	}
	keyless := list(t, []any{map[string]any{sku: ""}}, sku, 1)
	out := loop.Run(context.Background(), loop.Loop{Items: keyless})
	if !errors.Is(out.Err, loop.ErrItemKey) {
		t.Errorf("got %v", out.Err)
	}
}

func TestAnItemKeyIsAStringANumberOrAPositionAndEscapesASlash(t *testing.T) {
	for _, tc := range []struct {
		value any
		want  string
	}{{map[string]any{"k": "a/b"}, "a/b"}, {map[string]any{"k": 2.5}, "2.5"}, {map[string]any{"k": 7}, "7"}} {
		if got, err := loop.KeyOf(tc.value, "k", 0); err != nil || got != tc.want {
			t.Errorf("%v: got %q, %v", tc.value, got, err)
		}
	}
	if got, _ := loop.KeyOf("x", "", 4); got != "4" {
		t.Errorf("by position: got %q", got)
	}
	if got := loop.Segment("a/b.c"); got != "a%2Fb%2Ec" {
		t.Errorf("a slash must be escaped: got %q", got)
	}
}

// unsized is a source that gives pages and never says how many items it has.
type unsized struct{ of *loop.List }

func (u unsized) Next(ctx context.Context, bookmark string) (loop.Page, error) {
	return u.of.Next(ctx, bookmark)
}

func TestAC66EveryPageIsAskedItsLanesWithTheItemsLeftAndALastPageAlwaysKnowsThem(t *testing.T) {
	asked := func(items loop.Items) []int {
		var left []int
		loop.Run(context.Background(), loop.Loop{
			Items: items, Body: (&counter{}).body(double),
			LanesFor: func(n int) int { left = append(left, n); return 2 },
		})
		return left
	}
	if got := asked(list(t, numbers(5), "", 2)); !slices.Equal(got, []int{5, 3, 1}) {
		t.Errorf("a list of five in pages of two said %v left", got)
	}
	got := asked(unsized{list(t, numbers(5), "", 2)})
	if len(got) != 3 || got[0] >= 0 || got[1] >= 0 || got[2] != 1 {
		t.Errorf("a source with no total said %v left, want unknown until its last page", got)
	}
}
