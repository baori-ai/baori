package loop_test

import (
	"context"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/loop"
	"github.com/baori-ai/baori/runtime/internal/engine/slice"
)

// uneven makes an item take longer the lower its position, so lanes finish out of order.
func uneven(c *counter, size int) loop.Body {
	return func(_ context.Context, item loop.Item, carried any) (any, bool) {
		running := c.now.Add(1)
		for most := c.most.Load(); running > most; most = c.most.Load() {
			if c.most.CompareAndSwap(most, running) {
				break
			}
		}
		defer c.now.Add(-1)
		fields, _ := item.Value.(map[string]any)
		n, _ := fields["n"].(float64)
		<-time.After(time.Duration(size-int(n)) * time.Millisecond)
		total, _ := carried.(float64)
		return total + n, true
	}
}

func TestAcceptance4AnEachInLanesMatchesTheInOrderResultWhenLanesFinishOutOfOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const size = 1000
		run := func(lanes int) ([]loop.Result, int32) {
			c := &counter{}
			out := loop.Run(context.Background(), loop.Loop{
				Items: list(t, numbers(size), sku, 37), Body: uneven(c, size), Lanes: lanes,
			})
			if !out.Finished {
				t.Fatalf("lanes %d: the loop did not finish", lanes)
			}
			return out.Results, c.most.Load()
		}
		inOrder, one := run(1)
		lanes, most := run(loop.DefaultLanes)
		if !slices.Equal(inOrder, lanes) || one != 1 || most != loop.DefaultLanes {
			t.Errorf("lanes differ from the in-order run, or ran %d and %d at once", one, most)
		}
	})
}

func TestAcceptance5AReduceNeverRunsInParallelWhateverLanesItIsGiven(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for _, lanes := range []int{0, 1, 4, 64} {
			c := &counter{}
			out := loop.Run(context.Background(), loop.Loop{
				Items: list(t, numbers(300), "", 16), Body: uneven(c, 300), InOrder: true, Lanes: lanes, Start: 0.0,
			})
			if c.most.Load() != 1 || out.Carried != 44850.0 {
				t.Errorf("lanes %d: ran %d at once, carried %v", lanes, c.most.Load(), out.Carried)
			}
		}
	})
}

// dependent gives each item the count of items that started before it: items that secretly depend on each other.
func dependent() loop.Body {
	var mu sync.Mutex
	started := 0
	return func(context.Context, loop.Item, any) (any, bool) {
		mu.Lock()
		defer mu.Unlock()
		started++
		return started, true
	}
}

func TestAC26ShuffledLanesKeepResultsInItemOrderAndShowAHiddenDependency(t *testing.T) {
	shuffled := slice.Lanes{Shuffled: true, Seed: 11}
	run := func(body loop.Body, lanes slice.Lanes) []loop.Result {
		out := loop.Run(context.Background(), loop.Loop{
			Items: list(t, numbers(40), sku, 8), Body: body, Lanes: lanes.Cap(loop.DefaultLanes),
			Order: lanes.Order(),
		})
		if !out.Finished {
			t.Fatal("the loop did not finish")
		}
		return out.Results
	}
	honest := func(_ context.Context, item loop.Item, _ any) (any, bool) { return item.Key, true }
	if !slices.Equal(run(honest, slice.Lanes{InOrder: true}), run(honest, shuffled)) {
		t.Error("an honest loop gave a different result shuffled")
	}
	in := run(dependent(), slice.Lanes{InOrder: true})
	if slices.Equal(in, run(dependent(), shuffled)) {
		t.Error("a loop whose items depend on each other gave the in-order result shuffled")
	}
	for i, result := range run(dependent(), shuffled) {
		if result.Key != in[i].Key {
			t.Fatalf("shuffled results are not in item order: %v", result)
		}
	}
}
