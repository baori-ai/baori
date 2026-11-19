// Package loops is the one conformance suite of the checkpoint book. The book in this process, the embedded file and
// Postgres each run it, so every backend keeps a loop's progress the same way.
package loops

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store/checkpoints"
	"github.com/baori-ai/baori/runtime/internal/suite"
)

// Harness makes the book under test.
type Harness struct {
	Fresh func(t *testing.T) checkpoints.Book
}

// Run runs every check of the book.
func Run(t *testing.T, h Harness) {
	t.Helper()
	On(suite.Of(t), h)
}

// On runs every check on a real test or a recorder.
func On(t suite.T, h Harness) {
	t.Helper()
	t.Run("AC-1 a loop with no checkpoint reads none", func(t suite.T) { none(t, h) })
	t.Run("AC-1 AC-2 a checkpoint and its batch read back as saved", func(t suite.T) { saved(t, h) })
	t.Run("AC-33 a batch saved again after a crash keeps one result per item", func(t suite.T) { again(t, h) })
	t.Run("AC-1 runs and loops are kept apart and forgetting a run keeps the others", func(t suite.T) { apart(t, h) })
	t.Run("AC-2 loops saving at once each keep all of their batches", func(t suite.T) { parallel(t, h) })
}

const (
	run   = "run-1"
	other = "run-2"
	loop  = "orders"
)

func items(keys ...string) []checkpoints.Item {
	found := make([]checkpoints.Item, len(keys))
	for i, key := range keys {
		found[i] = checkpoints.Item{Key: key, Doc: json.RawMessage(fmt.Sprintf(`{"key":%q}`, key))}
	}
	return found
}

func keysOf(found []checkpoints.Item) []string {
	keys := make([]string, len(found))
	for i, item := range found {
		keys[i] = item.Key
	}
	return keys
}

func save(t suite.T, b checkpoints.Book, cp checkpoints.Checkpoint, batch []checkpoints.Item) {
	t.Helper()
	if err := b.Save(context.Background(), cp, batch); err != nil {
		t.Fatalf("saving %+v: %v", cp, err)
	}
}

func read(t suite.T, b checkpoints.Book, run, loop string) (checkpoints.Checkpoint, bool, []checkpoints.Item) {
	t.Helper()
	cp, ok, err := b.Checkpoint(context.Background(), run, loop)
	if err != nil {
		t.Fatalf("reading the checkpoint of %s %s: %v", run, loop, err)
	}
	found, err := b.Items(context.Background(), run, loop)
	if err != nil {
		t.Fatalf("reading the items of %s %s: %v", run, loop, err)
	}
	return cp, ok, found
}

func none(t suite.T, h Harness) {
	t.Helper()
	_, ok, found := read(t, h.Fresh(t.Testing()), run, loop)
	if ok || len(found) != 0 {
		t.Errorf("a fresh book holds a checkpoint (%v) or items %v", ok, keysOf(found))
	}
}

func saved(t suite.T, h Harness) {
	t.Helper()
	b := h.Fresh(t.Testing())
	first := checkpoints.Checkpoint{
		Run: run, Loop: loop, Bookmark: "2", Carried: json.RawMessage(`{"total":3}`), Count: 2,
		Status: checkpoints.Running,
	}
	save(t, b, first, items("a", "b"))
	last := checkpoints.Checkpoint{
		Run: run, Loop: loop, Bookmark: "3", Carried: json.RawMessage(`{"total":6}`), Count: 3,
		Status: checkpoints.Finished,
	}
	save(t, b, last, items("c"))
	cp, ok, found := read(t, b, run, loop)
	done := cp.Bookmark == "3" && cp.Count == 3 && cp.Status == checkpoints.Finished
	if !ok || !done || !sameJSON(cp.Carried, last.Carried) {
		t.Errorf("read back %+v (%v), want %+v", cp, ok, last)
	}
	if !reflect.DeepEqual(keysOf(found), []string{"a", "b", "c"}) || !sameJSON(found[1].Doc, items("b")[0].Doc) {
		t.Errorf("items read back %v", keysOf(found))
	}
}

func again(t suite.T, h Harness) {
	t.Helper()
	b := h.Fresh(t.Testing())
	save(t, b, checkpoints.Checkpoint{Run: run, Loop: loop, Bookmark: "2", Count: 2, Status: checkpoints.Running},
		items("a", "b"))
	repeated := []checkpoints.Item{{Key: "b", Doc: json.RawMessage(`{"key":"b","again":true}`)}, items("c")[0]}
	save(t, b, checkpoints.Checkpoint{Run: run, Loop: loop, Bookmark: "3", Count: 3, Status: checkpoints.Running},
		repeated)
	_, _, found := read(t, b, run, loop)
	if !reflect.DeepEqual(keysOf(found), []string{"a", "b", "c"}) || !sameJSON(found[1].Doc, repeated[0].Doc) {
		t.Errorf("after a batch ran again the items are %v", keysOf(found))
	}
}

func apart(t suite.T, h Harness) {
	t.Helper()
	b := h.Fresh(t.Testing())
	save(t, b, checkpoints.Checkpoint{Run: run, Loop: loop, Count: 1, Status: checkpoints.Running}, items("a"))
	save(t, b, checkpoints.Checkpoint{Run: run, Loop: "lines", Count: 1, Status: checkpoints.Running}, items("x"))
	save(t, b, checkpoints.Checkpoint{Run: other, Loop: loop, Count: 1, Status: checkpoints.Running}, items("b"))
	if _, _, found := read(t, b, run, "lines"); !reflect.DeepEqual(keysOf(found), []string{"x"}) {
		t.Errorf("the second loop of the run holds %v", keysOf(found))
	}
	if err := b.Forget(context.Background(), run); err != nil {
		t.Fatalf("forgetting the run: %v", err)
	}
	if _, ok, found := read(t, b, run, loop); ok || len(found) != 0 {
		t.Errorf("a forgotten run still holds a checkpoint (%v) or items %v", ok, keysOf(found))
	}
	if cp, ok, found := read(t, b, other, loop); !ok || cp.Count != 1 || !reflect.DeepEqual(keysOf(found), []string{"b"}) {
		t.Errorf("forgetting one run touched the other: %+v %v", cp, keysOf(found))
	}
}

// Writers is how many loops the parallel check saves at once.
const Writers = 8

func parallel(t suite.T, h Harness) {
	t.Helper()
	b := h.Fresh(t.Testing())
	var wg sync.WaitGroup
	errs := make([]error, Writers)
	for i := range Writers {
		wg.Go(func() {
			name := fmt.Sprintf("loop-%d", i)
			for batch := range 3 {
				cp := checkpoints.Checkpoint{Run: run, Loop: name, Count: batch + 1, Status: checkpoints.Running}
				if err := b.Save(context.Background(), cp, items(fmt.Sprintf("%d", batch))); err != nil {
					errs[i] = err
				}
			}
		})
	}
	wg.Wait()
	for i := range Writers {
		if errs[i] != nil {
			t.Fatalf("loop %d: %v", i, errs[i])
		}
		cp, _, found := read(t, b, run, fmt.Sprintf("loop-%d", i))
		if cp.Count != 3 || !reflect.DeepEqual(keysOf(found), []string{"0", "1", "2"}) {
			t.Errorf("loop %d holds %+v %v", i, cp, keysOf(found))
		}
	}
}

func sameJSON(a, b json.RawMessage) bool {
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && reflect.DeepEqual(x, y)
}
