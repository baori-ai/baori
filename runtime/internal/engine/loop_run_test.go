package engine_test

import (
	"context"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	doubled     = "double"
	inspect     = "inspect"
	inspectPath = "checked.inspect"
	gatherStep  = `{"id":"gather","kind":"code","step":"g"}`
	eachStep    = `{"id":"checked","kind":"each","reads":["gather.lines"],"itemKey":"sku",` +
		`"steps":[{"id":"` + inspect + `","kind":"code","step":"c"}]}`
	reduceStep = `{"id":"running","kind":"reduce","reads":["gather.lines"],"start":{"total":0},` +
		`"steps":[{"id":"add","kind":"code","step":"a"}]}`
)

func lines(skus ...string) map[string]any {
	values := make([]any, len(skus))
	for i, sku := range skus {
		values[i] = map[string]any{"sku": sku, "n": float64(i + 1)}
	}
	return map[string]any{"lines": values}
}

// busy counts the bodies of one step path running at once and the most it saw.
type busy struct{ now, most atomic.Int32 }

func (c *busy) enter() func() {
	running := c.now.Add(1)
	for most := c.most.Load(); running > most; most = c.most.Load() {
		if c.most.CompareAndSwap(most, running) {
			break
		}
	}
	<-time.After(time.Second)
	return func() { c.now.Add(-1) }
}

func itemOf(req wire.ExecuteRequest) map[string]any {
	item, _ := req.Context["item"].(map[string]any)
	return item
}

func (b *bench) gathering(skus ...string) {
	b.stub.On("gather", workertest.Script{
		Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			return wire.ExecuteResponse{Output: lines(skus...)}, nil
		},
	})
}

func TestAc19AnEachRunsItsStepsForEveryItemAndKeepsTheResultsInListOrder(t *testing.T) {
	inBubble(t, func(b *bench) {
		b.gathering("a", "b/c", "d.e")
		b.stub.On(inspectPath, workertest.Script{
			Execute: func(_ context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
				return wire.ExecuteResponse{Output: map[string]any{doubled: itemOf(req)["n"].(float64) * 2}}, nil
			},
		})
		runID := b.runToRest(planOf(b.t, gatherStep, eachStep), nil)
		if got := b.status(runID); got != store.RunCompleted {
			b.t.Fatalf("status: got %s", got)
		}
		want := []any{
			map[string]any{inspect: map[string]any{doubled: 2.0}},
			map[string]any{inspect: map[string]any{doubled: 4.0}},
			map[string]any{inspect: map[string]any{doubled: 6.0}},
		}
		if got := b.stepResult(runID, "checked").Output; !reflect.DeepEqual(got, want) {
			b.t.Errorf("the loop's output: got %v", got)
		}
		for _, path := range []string{"checked/a.inspect", "checked/b%2Fc.inspect", "checked/d%2Ee.inspect"} {
			if b.stepResult(runID, path).Status != "done" {
				b.t.Errorf("%s must be recorded done", path)
			}
		}
		if got := len(b.stub.CallsTo(workertest.EndpointExecute, inspectPath)); got != 3 {
			b.t.Errorf("the worker ran the inner step %d times, want 3", got)
		}
		b.expectValidStream(runID)
	})
}

func TestAc21AReduceRunsOneItemAtATimeAndKeepsTheLastCarriedValue(t *testing.T) {
	inBubble(t, func(b *bench) {
		b.gathering("a", "b", "c", "d", "e", "f")
		running := &busy{}
		b.stub.On("running.add", workertest.Script{
			Execute: func(_ context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
				defer running.enter()()
				carried, _ := req.Context["carried"].(map[string]any)
				total := carried[totalKey].(float64) + itemOf(req)["n"].(float64)
				return wire.ExecuteResponse{Output: map[string]any{totalKey: total}}, nil
			},
		})
		runID := b.runToRest(planOf(b.t, gatherStep, reduceStep), nil)
		got := b.stepResult(runID, "running").Output
		if !reflect.DeepEqual(got, map[string]any{totalKey: 21.0}) || b.status(runID) != store.RunCompleted {
			b.t.Errorf("got %v, %s", got, b.status(runID))
		}
		if most := running.most.Load(); most != 1 {
			b.t.Errorf("a reduce ran %d items at once", most)
		}
	})
}

func TestAc22AnEachWithNoSettingsRunsAtMostFourItemsAtOnce(t *testing.T) {
	inBubble(t, func(b *bench) {
		b.gathering("a", "b", "c", "d", "e", "f", "g", "h", "i", "j")
		running := &busy{}
		b.stub.On(inspectPath, workertest.Script{
			Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
				defer running.enter()()
				return wire.ExecuteResponse{Output: map[string]any{"ok": true}}, nil
			},
		})
		runID := b.runToRest(planOf(b.t, gatherStep, eachStep), nil)
		if most := running.most.Load(); most != 4 || b.status(runID) != store.RunCompleted {
			b.t.Errorf("at most %d at once, status %s; want 4 and done", most, b.status(runID))
		}
	})
}

func TestAc3ALoopWithADuplicateItemKeyOrAFailedItemFailsTheRun(t *testing.T) {
	inBubble(t, func(b *bench) {
		b.gathering("a", "b", "a")
		runID := b.runToRest(planOf(b.t, gatherStep, eachStep), nil)
		res := b.stepResult(runID, "checked")
		if b.status(runID) != store.RunFailed || !strings.Contains(res.Error, "two items of the list have the same key: a") {
			b.t.Errorf("got %s, %q", b.status(runID), res.Error)
		}
	})
	inBubble(t, func(b *bench) {
		b.gathering("a", "b")
		b.stub.On(inspectPath, workertest.Script{
			Execute: func(_ context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
				if itemOf(req)["sku"] == "b" {
					return wire.ExecuteResponse{}, &wire.CallError{Message: "no stock"}
				}
				return wire.ExecuteResponse{Output: map[string]any{}}, nil
			},
		})
		runID := b.runToRest(planOf(b.t, gatherStep, eachStep), nil)
		if b.status(runID) != store.RunFailed || b.stepResult(runID, "checked/b.inspect").Status != "failed" {
			b.t.Errorf("a failed item must fail the run: got %s", b.status(runID))
		}
	})
}
