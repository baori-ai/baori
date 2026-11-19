package runfolder

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store"
)

type records struct {
	run   store.Run
	steps []store.StepResult
	err   error
}

func (r records) LoadRun(string) (store.Run, []store.StepResult, error) { return r.run, r.steps, r.err }

func TestAC12AC9TheIndexSaysWhatIsOpenAndNoMoreThanTheRecordHolds(t *testing.T) {
	ctx := context.Background()
	f := NewInside()
	held := records{run: store.Run{ID: runOne, Agent: "orders", Status: "waiting"}, steps: []store.StepResult{
		{Path: "gather", Status: "done", Output: map[string]any{"n": 2}},
		{Path: "approve", Status: "waiting"},
		{Path: "checked/o-1.inspect", Status: "parked", Error: "the guard does not know whether ship took effect"},
	}}
	if err := (Indexer{Folder: f, Runs: held}).Moved(ctx, runOne); err != nil {
		t.Fatal(err)
	}
	got, _ := f.Get(ctx, runOne, "INDEX.md")
	for _, want := range []string{
		"# Run run_1 of orders", "Where the run stands: waiting, 1 of 3 steps recorded done",
		"Open: approve waiting, checked/o-1.inspect parked", "- gather: step gather, done, 7 bytes.",
		"- approve: step approve, waiting, 0 bytes.",
		"- [checked/o-1.inspect](checked/items-00001.json): step checked, parked, 0 bytes. the guard",
	} {
		if !strings.Contains(string(got), want) {
			t.Errorf("the index lacks %q:\n%s", want, got)
		}
	}
	erased := held
	erased.steps = []store.StepResult{{Path: "gather", Status: "done"}}
	if err := (Indexer{Folder: f, Runs: erased}).Moved(ctx, runOne); err != nil {
		t.Fatal(err)
	}
	got, _ = f.Get(ctx, runOne, "INDEX.md")
	if strings.Contains(string(got), "ship") || strings.Contains(string(got), "7 bytes") {
		t.Errorf("an erased line came back:\n%s", got)
	}
}

func TestAnIndexThatCannotBeReadOrWrittenSaysSo(t *testing.T) {
	ctx := context.Background()
	unread := Indexer{Folder: NewInside(), Runs: records{err: store.ErrNotFound}}
	if err := unread.Moved(ctx, runOne); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("a run that cannot be read gave %v", err)
	}
	if err := (Indexer{Folder: NewInside(), Runs: records{}}).Moved(ctx, "run.1"); !errors.Is(err, ErrOutside) {
		t.Errorf("a run id outside runs/ gave %v", err)
	}
}
