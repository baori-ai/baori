package subjects_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/runfolder"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/subjects"
)

// withFolders gives the kept subject run folders: each run's INDEX.md from its record and a NOTES.md naming Ann.
func withFolders(t *testing.T, k kept) (*runfolder.Inside, runfolder.Indexer) {
	t.Helper()
	folder := runfolder.NewInside()
	indexer := runfolder.Indexer{Folder: folder, Runs: k.runs, EraseRun: k.runs.EraseContent}
	k.service.Folders = indexer
	for _, id := range []string{runID, other} {
		if err := indexer.KeepNotes(context.Background(), id, "Ann writes from "+ann); err != nil {
			t.Fatal(err)
		}
	}
	return folder, indexer
}

func folderText(t *testing.T, folder *runfolder.Inside, id string) string {
	t.Helper()
	names, _ := folder.List(context.Background(), id)
	var all strings.Builder
	for _, name := range names {
		data, _ := folder.Get(context.Background(), id, name)
		all.WriteString(name + "\n" + string(data) + "\n")
	}
	return all.String()
}

const asker = "owner"

func TestAC8EraseReachesRunFoldersAndIndexLinesBesideRecordsMemoryAndKnowledge(t *testing.T) {
	k := keptAbout(t)
	folder, _ := withFolders(t, k)
	erased, err := k.service.Erase(context.Background(), subjects.Asked{Kind: customer, ID: c42, Who: asker})
	if err != nil {
		t.Fatal(err)
	}
	report := [...]int{erased.Runs, erased.Records, erased.Passages, erased.Files}
	if report != [...]int{1, 1, 1, 1} || erased.Pending != nil {
		t.Fatalf("the report is %+v", erased)
	}
	if text := folderText(t, folder, runID); namesAnyone(text, runfolder.Notes) || !strings.Contains(text, "INDEX.md") {
		t.Fatalf("the erased run's folder still names the person or lost its index:\n%s", text)
	}
	if !strings.Contains(folderText(t, folder, other), ann) {
		t.Fatal("a run not tagged with the subject lost its folder")
	}
	run, _, _ := k.runs.LoadRun(runID)
	if run.Input != nil {
		t.Fatalf("the run record still holds %v", run.Input)
	}
}

// namesAnyone says a folder's text still names the person or holds the file it should have lost.
func namesAnyone(text, file string) bool {
	return strings.Contains(text, ann) || strings.Contains(text, file)
}

func TestAC30EraseDuringALiveRunHoldsItsPartsAndFinishesThemWhenItEnds(t *testing.T) {
	k := keptAbout(t)
	folder, indexer := withFolders(t, k)
	run, _, _ := k.runs.LoadRun(runID)
	run.Status = store.RunRunning
	if err := k.runs.UpdateRun(run); err != nil {
		t.Fatal(err)
	}
	erased, err := k.service.Erase(context.Background(), subjects.Asked{Kind: customer, ID: c42, Who: asker})
	if err != nil {
		t.Fatal(err)
	}
	if erased.Runs != 0 || erased.Records != 1 || erased.Passages != 1 || !slices.Equal(erased.Pending, []string{runID}) {
		t.Fatalf("want memory and knowledge erased now and the live run pending, got %+v", erased)
	}
	waitsForTheRun(t, k, folder, indexer)
	run.Status = store.RunCompleted
	if err := k.runs.UpdateRun(run); err != nil {
		t.Fatal(err)
	}
	finishesWhenItEnds(t, k, folder, indexer)
}

// waitsForTheRun checks a live run's erasure is held, naming who asked and when, and its record is kept until it ends.
func waitsForTheRun(t *testing.T, k kept, folder *runfolder.Inside, indexer runfolder.Indexer) {
	t.Helper()
	held, err := folder.Get(context.Background(), runID, runfolder.Pending)
	var waiting runfolder.Waiting
	if err != nil || json.Unmarshal(held, &waiting) != nil || waiting.Who != asker || !waiting.At.Equal(nowOf()) {
		t.Fatalf("the pending erasure does not say who asked and when: %s, %v", held, err)
	}
	if err := indexer.Moved(context.Background(), runID); err != nil {
		t.Fatal(err)
	}
	if live, _, _ := k.runs.LoadRun(runID); live.Input == nil {
		t.Fatal("the live run's record was erased before it ended")
	}
}

// finishesWhenItEnds checks the held erasure is done once the run ends, and stays done when the index is built again.
func finishesWhenItEnds(t *testing.T, k kept, folder *runfolder.Inside, indexer runfolder.Indexer) {
	t.Helper()
	if err := indexer.Moved(context.Background(), runID); err != nil {
		t.Fatal(err)
	}
	if ended, _, _ := k.runs.LoadRun(runID); ended.Input != nil {
		t.Fatalf("the ended run still holds %v", ended.Input)
	}
	if text := folderText(t, folder, runID); namesAnyone(text, runfolder.Pending) {
		t.Fatalf("the ended run's folder still names the person:\n%s", text)
	}
	err := indexer.Moved(context.Background(), runID)
	if err != nil || strings.Contains(folderText(t, folder, runID), ann) {
		t.Fatalf("an erased line came back when the index was built again: %v", err)
	}
}
