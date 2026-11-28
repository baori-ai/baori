package engine

import (
	"context"
	"log/slog"
	"reflect"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/heldctx"
	"github.com/baori-ai/baori/runtime/internal/engine/scope"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

// seamRunner is a runner on the given worker, with only what the context seam reads.
func seamRunner(w Worker) *runner {
	return &runner{
		e:   &Engine{options: Options{Workers: NewWorkers("", w), Logger: slog.New(slog.DiscardHandler)}},
		run: store.Run{ID: "run-seam"},
	}
}

// plainWorker hides the stub's held contexts: a worker of before FR-18.
type plainWorker struct{ Worker }

// @obligation SD-00
func TestAC1ContextSeamKeepsTheFullSnapshot(t *testing.T) {
	top := scope.New(map[string]any{"orderId": "A"}, nil)
	top.Set("gather", map[string]any{"lines": strings.Repeat("x", heldctx.SlimFrom)}, false)
	item := top.Child()
	item.Set("item", map[string]any{"sku": "a"}, true)
	for _, w := range []Worker{workertest.New(), plainWorker{workertest.New()}} {
		r := seamRunner(w)
		for name, s := range map[string]*scope.Scope{"the run's context": top, "an item's context": item} {
			if got := r.contextFor(s); !reflect.DeepEqual(got, s.Snapshot()) {
				t.Errorf("%s through the seam: got %v, want the full snapshot", name, got)
			}
		}
		sent := r.contexts.Item(context.Background(), r.held(), item)
		full := sent.Values
		if sent.Held != nil {
			base, _ := item.Slim()
			full = base.Joined(sent.Values)
		}
		if !reflect.DeepEqual(full, item.Snapshot()) {
			t.Errorf("an item call's context laid over what it names: got %v, want the full snapshot", full)
		}
	}
}
