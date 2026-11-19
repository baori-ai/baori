package loop_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/loop"
	"github.com/baori-ai/baori/runtime/internal/engine/scope"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

const (
	first = "first"
	last  = "last"
)

func hostOf(kind, start string, lines any, run func(prefix string, own *scope.Scope) bool) loop.Host {
	sc := scope.New(map[string]any{"lines": lines}, []string{"input.lines"})
	step := &plan.Step{
		ID: "walk", Kind: kind, Reads: []string{"input.lines"}, Start: []byte(start),
		Steps: []plan.Step{{ID: first}, {ID: last}},
	}
	return loop.Host{
		Step: step, Scope: sc, Path: "walk", Lanes: loop.DefaultLanes,
		RunItem: func(_ context.Context, prefix string, own *scope.Scope) bool { return run(prefix, own) },
	}
}

func TestAc19AnEachHostGivesEveryItemsInnerResultsAndPathsUnderTheLoop(t *testing.T) {
	var mu sync.Mutex
	var prefixes []string
	h := hostOf(plan.KindEach, "", []any{"x", "y"}, func(prefix string, own *scope.Scope) bool {
		mu.Lock()
		prefixes = append(prefixes, prefix)
		mu.Unlock()
		item, _ := own.Lookup(loop.NameItem)
		own.Set(first, item, false)
		if _, carried := own.Lookup(loop.NameCarried); carried {
			t.Error("an each item has no carried value")
		}
		if !own.ReadsUntrusted([]string{loop.NameItem}) {
			t.Error("an item of an untrusted list is untrusted")
		}
		return true
	})
	output, finished, err := loop.Drive(context.Background(), h)
	want := []any{map[string]any{first: "x", last: nil}, map[string]any{first: "y", last: nil}}
	if err != nil || !finished || !reflect.DeepEqual(output, want) {
		t.Errorf("got %v, %v, %v", output, finished, err)
	}
	slices.Sort(prefixes)
	if !slices.Equal(prefixes, []string{"walk/0", "walk/1"}) {
		t.Errorf("got prefixes %v", prefixes)
	}
	if _, set := h.Scope.Lookup(first); set {
		t.Error("an item's results stay on its own context")
	}
}

func TestAc21AReduceHostThreadsTheLastStepsValueFromTheStart(t *testing.T) {
	h := hostOf(plan.KindReduce, `{"n":0}`, []any{1.0, 2.0, 3.0}, func(_ string, own *scope.Scope) bool {
		item, _ := own.Lookup(loop.NameItem)
		carried, _ := own.Lookup(loop.NameCarried + ".n")
		own.Set(last, map[string]any{"n": carried.(float64) + item.(float64)}, false)
		return true
	})
	output, finished, err := loop.Drive(context.Background(), h)
	if err != nil || !finished || !reflect.DeepEqual(output, map[string]any{"n": 6.0}) {
		t.Errorf("got %v, %v, %v", output, finished, err)
	}
}

func TestAHostStopsAtAStoppedItemAndRefusesAListThatIsNotOne(t *testing.T) {
	stopped := hostOf(plan.KindReduce, "", []any{1.0}, func(string, *scope.Scope) bool { return false })
	if _, finished, err := loop.Drive(context.Background(), stopped); finished || err != nil {
		t.Errorf("a stopped item: got %v, %v", finished, err)
	}
	notList := hostOf(plan.KindEach, "", "text", func(string, *scope.Scope) bool { return true })
	if _, _, err := loop.Drive(context.Background(), notList); !errors.Is(err, loop.ErrNotAList) {
		t.Errorf("got %v", err)
	}
	twice := []any{map[string]any{"k": "a"}, map[string]any{"k": "a"}}
	dup := hostOf(plan.KindEach, "", twice, func(string, *scope.Scope) bool { return true })
	dup.Step.ItemKey = "k"
	if _, _, err := loop.Drive(context.Background(), dup); !errors.Is(err, loop.ErrDuplicateKey) {
		t.Errorf("got %v", err)
	}
	none := hostOf(plan.KindEach, "", nil, nil)
	none.Step.Reads = nil
	output, finished, err := loop.Drive(context.Background(), none)
	if !finished || err != nil || len(output.([]any)) != 0 {
		t.Errorf("a loop with no list goes through nothing: got %v, %v, %v", output, finished, err)
	}
}

func TestAc1AReduceHostResumesFromItsCheckpointWithTheCarriedValue(t *testing.T) {
	var ran []string
	h := hostOf(plan.KindReduce, `0`, []any{1.0, 2.0, 3.0, 4.0}, func(prefix string, own *scope.Scope) bool {
		ran = append(ran, prefix)
		item, _ := own.Lookup(loop.NameItem)
		carried, _ := own.Lookup(loop.NameCarried)
		own.Set(last, carried.(float64)+item.(float64), false)
		return true
	})
	results := []loop.Result{{Key: "0", Value: 1.0}, {Key: "1", Value: 3.0}}
	h.Resume = &loop.Resume{Bookmark: "2", Carried: 3.0, Results: results}
	var ended loop.Outcome
	h.Ended = func(out loop.Outcome) { ended = out }
	output, finished, err := loop.Drive(context.Background(), h)
	if err != nil || !finished || output != 10.0 || !slices.Equal(ran, []string{"walk/2", "walk/3"}) {
		t.Errorf("got %v, %v, %v, ran %v", output, finished, err, ran)
	}
	if !ended.Finished || len(ended.Results) != 2 {
		t.Errorf("ended with %+v", ended)
	}
}

func TestAc1AnEachHostResumedKeepsTheResultsBeforeItsBookmarkFirst(t *testing.T) {
	h := hostOf(plan.KindEach, "", []any{"x", "y", "z"}, func(_ string, own *scope.Scope) bool {
		item, _ := own.Lookup(loop.NameItem)
		own.Set(first, item, false)
		return true
	})
	results := []loop.Result{{Key: "0", Value: "kept x"}, {Key: "1", Value: "kept y"}}
	h.Resume = &loop.Resume{Bookmark: "2", Results: results}
	output, _, err := loop.Drive(context.Background(), h)
	want := []any{"kept x", "kept y", map[string]any{first: "z", last: nil}}
	if err != nil || !reflect.DeepEqual(output, want) {
		t.Errorf("got %v, %v", output, err)
	}
}
