package runfolder

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// Pending is the file in a live run's folder saying a subject's erasure waits for the run to end: who asked and when,
// never the subject. The guard erases the run's record and folder at its end and removes the file.
const Pending = "ERASE-PENDING.json"

// Swept is the file the retention sweep leaves in a folder whose working files it removed, saying when; Moved never
// writes them again.
const Swept = "SWEPT.json"

// Waiting is what Pending holds.
type Waiting struct {
	Who string    `json:"who"`
	At  time.Time `json:"at"`
}

// Live says whether a run is still going, so erasing its record now would break it: running, waiting, parked, queued
// or held.
func Live(status string) bool {
	return slices.Contains([]string{store.RunRunning, store.RunWaiting, store.RunParked, store.RunQueued, store.RunHeld},
		status)
}

// Erase removes what a run's folder holds of a person once its record was erased: NOTES.md, which the guard cannot
// read for whom it names, and every working file the erased record no longer gives; INDEX.md is written again from
// the erased record, so no line names them. It gives how many files it removed.
func (x Indexer) Erase(ctx context.Context, runID string) (int, error) {
	before, err := x.Folder.List(ctx, runID)
	if err != nil {
		return 0, err
	}
	for _, name := range []string{Notes, Pending} {
		if err := x.Folder.Remove(ctx, runID, name); err != nil && !errors.Is(err, ErrNotFound) {
			return 0, err
		}
	}
	if err := x.Moved(ctx, runID); err != nil {
		return 0, err
	}
	after, err := x.Folder.List(ctx, runID)
	removed := 0
	for _, name := range before {
		if !slices.Contains(after, name) {
			removed++
		}
	}
	return removed, err
}

// Hold marks a live run's erasure as pending until the run ends, with who asked and when.
func (x Indexer) Hold(ctx context.Context, runID, who string, at time.Time) error {
	data, _ := json.Marshal(Waiting{Who: who, At: at.UTC()})
	return x.Folder.Put(ctx, runID, Pending, data)
}

// FinishPending finishes the erasure that waited for a run to end, once it has ended, and says whether there was one:
// the daily sweep and the guard's start call it for every ended run, so one its last status change missed is not lost.
func (x Indexer) FinishPending(ctx context.Context, runID string) (bool, error) {
	run, _, err := x.Runs.LoadRun(runID)
	if err != nil {
		return false, fmt.Errorf("reading run %s for its pending erasure: %w", runID, err)
	}
	return x.finishPending(ctx, run)
}

// finishPending erases a run whose erasure waited for it to end, once it has ended: its record through EraseRun, its
// loop checkpoints, then its folder. It says whether there was one.
func (x Indexer) finishPending(ctx context.Context, run store.Run) (bool, error) {
	if x.EraseRun == nil || Live(run.Status) {
		return false, nil
	}
	if _, err := x.Folder.Get(ctx, run.ID, Pending); err != nil {
		if errors.Is(err, ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	if err := x.EraseRun(run.ID); err != nil {
		return false, err
	}
	if x.Loops != nil {
		if err := x.Loops.Forget(ctx, run.ID); err != nil {
			return false, err
		}
	}
	_, err := x.Erase(ctx, run.ID)
	return true, err
}
