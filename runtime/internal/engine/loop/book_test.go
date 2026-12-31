package loop_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/loop"
	"github.com/baori-ai/baori/runtime/internal/engine/scope"
	"github.com/baori-ai/baori/runtime/internal/store/checkpoints"
)

var errBook = errors.New("the book is away")

// oneBook holds one checkpoint and its items, and the read that fails.
type oneBook struct {
	checkpoints.Book
	cp    *checkpoints.Checkpoint
	items []checkpoints.Item
	fails string
}

func (b oneBook) Checkpoint(context.Context, string, string) (checkpoints.Checkpoint, bool, error) {
	if b.fails == "checkpoint" {
		return checkpoints.Checkpoint{}, false, errBook
	}
	if b.cp == nil {
		return checkpoints.Checkpoint{}, false, nil
	}
	return *b.cp, true, nil
}

func (b oneBook) Items(context.Context, string, string) ([]checkpoints.Item, error) {
	if b.fails == "items" {
		return nil, errBook
	}
	return b.items, nil
}

func TestACheckpointReadBackIsWhatWasWritten(t *testing.T) {
	saved := loop.Saved{
		Bookmark: "p2", Carried: "sum", Count: 2, Finished: true, Results: []loop.Result{{Key: "a", Value: "x"}},
	}
	cp, items := saved.Entry("run_1", "all")
	if cp.Status != checkpoints.Finished || cp.Run != "run_1" || cp.Loop != "all" {
		t.Errorf("wrote %+v", cp)
	}
	resume, count, err := loop.ResumeFrom(context.Background(), oneBook{cp: &cp, items: items}, "run_1", "all")
	want := &loop.Resume{Bookmark: "p2", Carried: "sum", Results: saved.Results}
	if err != nil || count != 2 || !reflect.DeepEqual(resume, want) {
		t.Errorf("read %+v, %d, %v", resume, count, err)
	}
}

func TestALoopWithNoCheckpointStartsAtItsBeginningAndAFailedReadIsSaid(t *testing.T) {
	resume, count, err := loop.ResumeFrom(context.Background(), oneBook{}, "run_1", "all")
	if resume != nil || count != 0 || err != nil {
		t.Errorf("got %v, %d, %v", resume, count, err)
	}
	for _, read := range []string{"checkpoint", "items"} {
		book := oneBook{cp: &checkpoints.Checkpoint{}, fails: read}
		if _, _, err := loop.ResumeFrom(context.Background(), book, "run_1", "all"); !errors.Is(err, errBook) {
			t.Errorf("a failed read of the %s gave %v", read, err)
		}
	}
}

func TestTheItemsACheckpointKeptAreCountedAndThenEachThatFinishes(t *testing.T) {
	started, finished := 0, 0
	host := loop.Host{
		Resume:  &loop.Resume{Results: make([]loop.Result, 3)},
		RunItem: func(_ context.Context, prefix string, _ *scope.Scope) bool { return prefix != "stops" },
	}
	host.Counted(func(kept int) { started = kept }, func() { finished++ })
	for _, item := range []string{"one", "stops", "two"} {
		host.RunItem(context.Background(), item, nil)
	}
	if started != 3 || finished != 2 {
		t.Errorf("started at %d and finished %d, want 3 and 2", started, finished)
	}
}
