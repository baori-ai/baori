package loop_test

import (
	"context"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/loop"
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
