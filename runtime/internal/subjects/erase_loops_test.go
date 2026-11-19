package subjects_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/runfolder"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/checkpoints"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/subjects"
)

// books gives a checkpoint book of each store backend: the one in this process that --store memory keeps, and the
// loop tables of a SQL store, which the embedded file and Postgres share.
func books(t *testing.T) map[string]checkpoints.Book {
	t.Helper()
	file, err := embedded.Open(context.Background(), filepath.Join(t.TempDir(), "baori.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = file.Close() })
	return map[string]checkpoints.Book{"inside": checkpoints.NewInside(), "embedded": file.Checkpoints()}
}

// checkpointAnn writes a reduce's checkpoint carrying Ann and an item result naming her, for each run.
func checkpointAnn(t *testing.T, book checkpoints.Book, runs ...string) {
	t.Helper()
	for _, id := range runs {
		cp := checkpoints.Checkpoint{
			Run: id, Loop: "walk", Carried: []byte(`"` + ann + `"`), Count: 1,
			Status: checkpoints.Running,
		}
		items := []checkpoints.Item{{Key: "0", Doc: []byte(`"` + ann + `"`)}}
		if err := book.Save(context.Background(), cp, items); err != nil {
			t.Fatal(err)
		}
	}
}

// held says whether the book still holds a checkpoint or an item result of the run.
func held(t *testing.T, book checkpoints.Book, id string) bool {
	t.Helper()
	_, found, err := book.Checkpoint(context.Background(), id, "walk")
	items, itemsErr := book.Items(context.Background(), id, "walk")
	if err != nil || itemsErr != nil {
		t.Fatal(err, itemsErr)
	}
	return found || len(items) > 0
}

func TestAC8EraseForgetsTheLoopCheckpointsAndItemResultsOfAnErasedRunOnEveryBook(t *testing.T) {
	for name, book := range books(t) {
		t.Run(name, func(t *testing.T) {
			k := keptAbout(t)
			k.service.Loops = book
			checkpointAnn(t, book, runID, other)
			if _, err := k.service.Erase(context.Background(), subjects.Asked{Kind: customer, ID: c42}); err != nil {
				t.Fatal(err)
			}
			if held(t, book, runID) {
				t.Fatal("the erased run's loop checkpoint or item results are still kept")
			}
			if !held(t, book, other) {
				t.Fatal("a run not tagged with the subject lost its checkpoint")
			}
		})
	}
}

func TestAC30AnErasureThatWaitedForgetsTheRunsLoopCheckpointsWhenItEnds(t *testing.T) {
	for name, book := range books(t) {
		t.Run(name, func(t *testing.T) {
			k := keptAbout(t)
			_, indexer := withFolders(t, k)
			indexer.Loops = book
			k.service.Folders, k.service.Loops = indexer, book
			setStatus(t, k, store.RunRunning)
			checkpointAnn(t, book, runID)
			if _, err := k.service.Erase(context.Background(), subjects.Asked{Kind: customer, ID: c42}); err != nil {
				t.Fatal(err)
			}
			if !held(t, book, runID) {
				t.Fatal("the live run lost its checkpoint before it ended")
			}
			setStatus(t, k, store.RunCompleted)
			if err := indexer.Moved(context.Background(), runID); err != nil {
				t.Fatal(err)
			}
			if held(t, book, runID) {
				t.Fatal("the ended run's loop checkpoint or item results are still kept")
			}
		})
	}
}

func TestAC30AnErasureThatWaitedIsKeptWhenItsCheckpointsCannotBeForgotten(t *testing.T) {
	k := keptAbout(t)
	folder, indexer := withFolders(t, k)
	indexer.Loops = refusing{checkpoints.NewInside()}
	if err := indexer.Hold(context.Background(), runID, "owner", nowOf()); err != nil {
		t.Fatal(err)
	}
	setStatus(t, k, store.RunCompleted)
	if err := indexer.Moved(context.Background(), runID); err == nil {
		t.Fatal("a checkpoint that could not be forgotten was not reported")
	}
	if _, err := folder.Get(context.Background(), runID, runfolder.Pending); err != nil {
		t.Fatalf("the pending erasure was lost: %v", err)
	}
}

func TestAC8EraseReportsACheckpointBookItCannotReach(t *testing.T) {
	k := keptAbout(t)
	k.service.Loops = refusing{checkpoints.NewInside()}
	if _, err := k.service.Erase(context.Background(), subjects.Asked{Kind: customer, ID: c42}); err == nil {
		t.Fatal("an erase that could not forget the checkpoints was reported done")
	}
}

// refusing is a checkpoint book that cannot forget.
type refusing struct{ checkpoints.Book }

func (refusing) Forget(context.Context, string) error { return checkpoints.ErrUnreachable }

// setStatus moves the subject's run to a status.
func setStatus(t *testing.T, k kept, status string) {
	t.Helper()
	run, _, _ := k.runs.LoadRun(runID)
	run.Status = status
	if err := k.runs.UpdateRun(run); err != nil {
		t.Fatal(err)
	}
}
