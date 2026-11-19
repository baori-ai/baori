package runfolder

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/runfolder/index"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const (
	planted = "sk-live-PLANTED\"secret\\value"
	runOne  = "run_1"
	done    = "done"
)

// sealer seals by base64, keeping each context it was given, so a test can open what it sealed and see the binding.
type sealer struct {
	contexts []string
	err      error
}

func (s *sealer) SealValue(value any, context []byte) (string, error) {
	s.contexts = append(s.contexts, string(context))
	data, _ := json.Marshal(value)
	return "sealed:" + base64.StdEncoding.EncodeToString(data), s.err
}

func open(t *testing.T, text []byte) string {
	t.Helper()
	data, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(string(text), "sealed:"))
	if err != nil {
		t.Fatalf("not sealed: %.80s", text)
	}
	return string(data)
}

func bigRun() records {
	steps := []store.StepResult{
		{Path: "fetch", Status: done, Output: map[string]any{"body": strings.Repeat("x", BigOutput) + planted}},
		{Path: "small", Status: "failed", Error: "the call sent " + planted},
	}
	for i := range Batch + 1 {
		steps = append(steps, store.StepResult{
			Path: fmt.Sprintf("orders/o-%04d.ship", i), Status: done,
			Output: map[string]any{"n": i, "token": planted},
		})
	}
	return records{run: store.Run{ID: runOne, Agent: "orders", Status: "running"}, steps: steps}
}

func everything(t *testing.T, f Folder, run string) map[string]string {
	t.Helper()
	names, err := f.List(context.Background(), run)
	if err != nil {
		t.Fatal(err)
	}
	held := map[string]string{}
	for _, name := range names {
		data, _ := f.Get(context.Background(), run, name)
		held[name] = string(data)
	}
	return held
}

// noSecretIn fails for every file of the folder that holds the planted secret, as it is or as JSON writes it, a
// sealed file opened first.
func noSecretIn(t *testing.T, held map[string]string) {
	t.Helper()
	quoted, _ := json.Marshal(planted)
	for file, data := range held {
		if strings.HasSuffix(file, sealedSuffix) {
			data = open(t, []byte(data))
		}
		if strings.Contains(data, planted) || strings.Contains(data, string(quoted[1:len(quoted)-1])) {
			t.Errorf("%s holds the secret: %.200s", file, data)
		}
	}
}

func keptWithNotes(t *testing.T, f Folder, seal Sealer) map[string]string {
	t.Helper()
	x := Indexer{Folder: f, Runs: bigRun(), Sealer: seal, Secrets: func() []string { return []string{"", planted} }}
	if err := x.KeepNotes(context.Background(), runOne, "remember "+planted); err != nil {
		t.Fatal(err)
	}
	return everything(t, f, runOne)
}

func TestAC11ASecretPlantedInAStepIsInNoFileOfTheRunsFolderSealedOrNot(t *testing.T) {
	for name, f := range backends(t) {
		t.Run(name, func(t *testing.T) {
			for _, seal := range []Sealer{nil, &sealer{}} {
				held := keptWithNotes(t, f, seal)
				noSecretIn(t, held)
				if !strings.Contains(held[Notes], "remember "+Withheld) ||
					!strings.Contains(held[index.Name], "[NOTES.md](NOTES.md)") {
					t.Errorf("the notes are %q and the index %.300s", held[Notes], held[index.Name])
				}
			}
		})
	}
}

func TestAC11WorkingFilesAreSortedByStepInBatchesAndBigOutputsSealedWhenTheStoreSeals(t *testing.T) {
	ctx := context.Background()
	f, seal := NewInside(), &sealer{}
	if err := (Indexer{Folder: f, Runs: bigRun(), Sealer: seal}).Moved(ctx, runOne); err != nil {
		t.Fatal(err)
	}
	held := everything(t, f, runOne)
	want := []string{
		"fetch/fetch.json.sealed", "orders/items-00001.json.sealed", "orders/items-00002.json.sealed",
		"orders/" + index.Name, index.Name,
	}
	if got := slices.Sorted(maps.Keys(held)); !slices.Equal(got, slices.Sorted(slices.Values(want))) {
		t.Errorf("the folder holds %v", got)
	}
	var batch []workItem
	if err := json.Unmarshal([]byte(open(t, []byte(held["orders/items-00002.json.sealed"]))), &batch); err != nil ||
		len(batch) != 1 || batch[0].Path != "orders/o-0500.ship" {
		t.Errorf("the second batch is %v (%v)", batch, err)
	}
	if !strings.Contains(seal.contexts[0], "run_1\x00fetch/fetch.json.sealed") {
		t.Errorf("the seal is bound to %q", seal.contexts[0])
	}
	if !strings.Contains(held["orders/"+index.Name], "(items-00002.json.sealed)") ||
		!strings.Contains(held[index.Name], "[fetch](fetch/fetch.json.sealed)") {
		t.Errorf("the indexes do not link the working files:\n%.600s", held[index.Name])
	}
}

func TestAC9AWorkingFileTheErasedRecordNoLongerGivesIsRemoved(t *testing.T) {
	ctx := context.Background()
	f := NewInside()
	if err := (Indexer{Folder: f, Runs: bigRun()}).Moved(ctx, runOne); err != nil {
		t.Fatal(err)
	}
	erased := records{run: bigRun().run, steps: []store.StepResult{{Path: "small", Status: "failed"}}}
	if err := (Indexer{Folder: f, Runs: erased}).Moved(ctx, runOne); err != nil {
		t.Fatal(err)
	}
	if held := everything(t, f, runOne); len(held) != 1 {
		t.Errorf("after the record was erased the folder still holds %d files", len(held))
	}
}

func TestAFolderThatCannotBeKeptSaysSo(t *testing.T) {
	ctx := context.Background()
	failing := &sealer{err: errors.New("no key")}
	if err := (Indexer{Folder: NewInside(), Runs: bigRun(), Sealer: failing}).Moved(ctx, runOne); err == nil ||
		!strings.Contains(err.Error(), "sealing") {
		t.Errorf("a seal that fails gave %v", err)
	}
	if err := (Indexer{Folder: NewInside(), Runs: bigRun()}).KeepNotes(ctx, "run.1", "x"); !errors.Is(err, ErrOutside) {
		t.Errorf("notes outside runs/ gave %v", err)
	}
	for name, f := range backends(t) {
		if err := f.Remove(ctx, runOne, "../x"); !errors.Is(err, ErrOutside) {
			t.Errorf("%s: removing outside gave %v", name, err)
		}
		if err := f.Remove(ctx, "run_9", index.Name); err != nil {
			t.Errorf("%s: removing from a run with no folder gave %v", name, err)
		}
		w := Withholding{Folder: f}
		if err := w.Put(ctx, runOne, "a.txt", []byte("x")); err != nil {
			t.Fatal(err)
		}
		if err := w.Remove(ctx, runOne, "a.txt"); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if err := w.RemoveRun(ctx, runOne); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestAWorkingFileThatCannotBeWrittenSaysSoAndAPathBecomesOneName(t *testing.T) {
	ctx := context.Background()
	bad := records{run: store.Run{ID: runOne}, steps: []store.StepResult{{Path: "loop/a", Output: make(chan int)}}}
	if err := (Indexer{Folder: NewInside(), Runs: bad}).Moved(ctx, runOne); err == nil ||
		!strings.Contains(err.Error(), "writing") {
		t.Errorf("an output that cannot be written gave %v", err)
	}
	if got := flat("a.b/c:d\\e\x00"); got != "a-b-c-d-e-" {
		t.Errorf("flat gave %q", got)
	}
	l := Local{Root: t.TempDir()}
	if err := l.Put(ctx, runOne, "step/"+index.Name, []byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := l.Remove(ctx, runOne, "step"); err == nil {
		t.Error("removing a step folder that holds files gave no error")
	}
}
