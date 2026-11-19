package runfolder

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func backends(t *testing.T) map[string]Folder {
	t.Helper()
	return map[string]Folder{"local": Local{Root: filepath.Join(t.TempDir(), "runs")}, "inside": NewInside()}
}

func TestAC11AFileRoundTripsAndListsSortedUnderItsRun(t *testing.T) {
	ctx := context.Background()
	for name, f := range backends(t) {
		t.Run(name, func(t *testing.T) {
			for _, file := range []string{"orders/o-2.json", "INDEX.md", "orders/o-1.json"} {
				if err := f.Put(ctx, "run_1", file, []byte(file)); err != nil {
					t.Fatalf("put %s: %v", file, err)
				}
			}
			if err := f.Put(ctx, "run_1", "INDEX.md", []byte("again")); err != nil {
				t.Fatal(err)
			}
			got, err := f.Get(ctx, "run_1", "INDEX.md")
			if err != nil || string(got) != "again" {
				t.Errorf("the index reads %q (%v)", got, err)
			}
			listed, err := f.List(ctx, "run_1")
			if want := []string{"INDEX.md", "orders/o-1.json", "orders/o-2.json"}; err != nil || !slices.Equal(listed, want) {
				t.Errorf("the run lists %v (%v)", listed, err)
			}
			if listed, _ := f.List(ctx, "run_2"); len(listed) != 0 {
				t.Errorf("another run lists %v", listed)
			}
			if _, err := f.Get(ctx, "run_2", "INDEX.md"); !errors.Is(err, ErrNotFound) {
				t.Errorf("another run's index gave %v", err)
			}
			if err := f.RemoveRun(ctx, "run_1"); err != nil {
				t.Fatal(err)
			}
			if _, err := f.Get(ctx, "run_1", "INDEX.md"); !errors.Is(err, ErrNotFound) {
				t.Errorf("after the removal the index gave %v", err)
			}
			if err := f.RemoveRun(ctx, "run_1"); err != nil {
				t.Errorf("removing a removed run gave %v", err)
			}
		})
	}
}

func TestAC37ARunIDOrStepNameWithSeparatorsOrDotsIsRefusedAndNothingOutsideRunsChanges(t *testing.T) {
	ctx := context.Background()
	refusedRuns := []string{"", "..", "run/1", `run\1`, "run.1", "c:", "run\x00"}
	refusedNames := []string{"", "/etc/passwd", "../x", "a/../../x", "step.one/x.json", `a\b`, ".hidden", "a//b", "c:x"}
	for name, f := range backends(t) {
		t.Run(name, func(t *testing.T) {
			for _, run := range refusedRuns {
				if err := f.Put(ctx, run, "x.json", nil); !errors.Is(err, ErrOutside) {
					t.Errorf("run id %q gave %v", run, err)
				}
				if err := f.RemoveRun(ctx, run); !errors.Is(err, ErrOutside) {
					t.Errorf("removing run id %q gave %v", run, err)
				}
				if _, err := f.List(ctx, run); !errors.Is(err, ErrOutside) {
					t.Errorf("listing run id %q gave %v", run, err)
				}
			}
			for _, file := range refusedNames {
				if err := f.Put(ctx, "run_1", file, nil); !errors.Is(err, ErrOutside) {
					t.Errorf("name %q gave %v", file, err)
				}
				if _, err := f.Get(ctx, "run_1", file); !errors.Is(err, ErrOutside) {
					t.Errorf("reading %q gave %v", file, err)
				}
			}
		})
	}
}

func TestAC37ALinkPlantedInARunFolderLeadsNowhereOutsideIt(t *testing.T) {
	ctx := context.Background()
	base := t.TempDir()
	outside := filepath.Join(base, "secret.txt")
	if err := os.WriteFile(outside, []byte("kept"), 0o600); err != nil {
		t.Fatal(err)
	}
	f := Local{Root: filepath.Join(base, "runs")}
	if err := f.Put(ctx, "run_1", "INDEX.md", []byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(base, "runs", "run_1", "leak.txt")); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Get(ctx, "run_1", "leak.txt"); err == nil {
		t.Error("a link read a file outside the run's folder")
	}
	if err := f.Put(ctx, "run_1", "leak.txt", []byte("over")); err != nil {
		t.Fatalf("replacing the link gave %v", err)
	}
	if data, _ := os.ReadFile(outside); string(data) != "kept" {
		t.Errorf("a write through a link changed a file outside runs/: %q", data)
	}
}

func TestAFolderThatCannotBeMadeOrReadSaysSo(t *testing.T) {
	ctx := context.Background()
	base := t.TempDir()
	blocked := filepath.Join(base, "runs")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	f := Local{Root: blocked}
	if err := f.Put(ctx, "run_1", "INDEX.md", nil); err == nil {
		t.Error("a run folder under a file was made")
	}
	if _, err := f.Get(ctx, "run_1", "INDEX.md"); err == nil {
		t.Error("a run folder under a file was read")
	}
	if _, err := f.List(ctx, "run_1"); err == nil {
		t.Error("a run folder under a file was listed")
	}
}
