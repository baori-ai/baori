// Package retention removes the working files of run folders once their period has passed (section 7, B22): a run
// that finished keeps them for the period after it finished, 14 days by default; a failed or parked run keeps them
// until it is resolved, its status leaving failed or parked, and then for the same period. The daily sweep runs it on
// the guard's clock. INDEX.md and NOTES.md stay: they follow the run record's own retention. Before it removes any, it
// finishes every erasure that waited for a run that has since ended, and it never removes one still waiting.
package retention

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"time"

	"github.com/baori-ai/baori/runtime/internal/runfolder"
	"github.com/baori-ai/baori/runtime/internal/runfolder/index"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// DefaultDays is how many days a run's working files are kept after it finished, when its plan sets none.
const DefaultDays = 14

// day is one day of the period.
const day = 24 * time.Hour

// Runs reads the runs of one status and a run's events from the run database.
type Runs interface {
	Runs(status string) ([]store.Run, error)
	Events(runID string, from int) ([]store.Event, error)
}

// ended gives the statuses of a run that is resolved: its period runs from its last event. Failed and parked runs are
// not among them, so they keep their files until they are resolved.
func ended() []string {
	return []string{store.RunCompleted, store.RunStopped, store.RunSkipped}
}

// over gives the statuses of a run that will not move again by itself, so an erasure that waited for it can finish.
func over() []string {
	return append(ended(), store.RunFailed)
}

// Sweep removes the folders of the resolved runs whose period has passed.
type Sweep struct {
	Folder runfolder.Folder
	Runs   Runs
	Now    func() time.Time
	// Pending finishes the erasure that waited for a run, once it has ended: runfolder's Indexer.FinishPending. Nil
	// finishes none.
	Pending func(ctx context.Context, runID string) (bool, error)
	// Least gives the days every folder is kept at the least, whatever a run's plan says. Nil is none.
	Least func(ctx context.Context) (int, error)
	least int
}

// FinishPending finishes the erasure that waited for each run that has ended and gives the runs it finished. One that
// cannot be finished is named in the error and stays waiting, and the sweep goes on with the others.
func (s Sweep) FinishPending(ctx context.Context) ([]string, error) {
	if s.Pending == nil {
		return nil, nil
	}
	var finished []string
	var failed []error
	for _, status := range over() {
		runs, err := s.Runs.Runs(status)
		if err != nil {
			return finished, fmt.Errorf("reading the %s runs: %w", status, err)
		}
		for _, run := range runs {
			done, err := s.Pending(ctx, run.ID)
			if done && err == nil {
				finished = append(finished, run.ID)
			}
			if err != nil {
				failed = append(failed, fmt.Errorf("the erasure waiting for run %s: %w", run.ID, err))
			}
		}
	}
	return finished, errors.Join(failed...)
}

// Run finishes every erasure that waited for an ended run, then removes every folder whose period has passed and
// gives the runs it removed. While the least days cannot be read it removes none. A folder that cannot be removed is
// named in the error, and the sweep goes on with the others.
func (s Sweep) Run(ctx context.Context) ([]string, error) {
	now := s.Now()
	var removed []string
	_, pending := s.FinishPending(ctx)
	failed := []error{pending}
	if s.Least != nil {
		least, err := s.Least(ctx)
		if err != nil {
			return nil, errors.Join(pending, err)
		}
		s.least = least
	}
	for _, status := range ended() {
		runs, err := s.Runs.Runs(status)
		if err != nil {
			return removed, fmt.Errorf("reading the %s runs: %w", status, err)
		}
		for _, run := range runs {
			gone, err := s.removeDue(ctx, run, now)
			if gone {
				removed = append(removed, run.ID)
			}
			if err != nil {
				failed = append(failed, fmt.Errorf("run %s: %w", run.ID, err))
			}
		}
	}
	return removed, errors.Join(failed...)
}

// removeDue removes a resolved run's working files when its period has passed, and says whether it removed any. The
// INDEX.md files and NOTES.md stay: they follow the run record's own retention; an erasure still waiting stays, so it
// is finished later; and Swept is left, so the run's next index never writes the working files again.
func (s Sweep) removeDue(ctx context.Context, run store.Run, now time.Time) (bool, error) {
	due, err := s.due(run, now)
	if err != nil || !due {
		return false, err
	}
	names, err := s.Folder.List(ctx, run.ID)
	removed := false
	for _, name := range names {
		if err != nil {
			break
		}
		if kept(name) {
			continue
		}
		err = s.Folder.Remove(ctx, run.ID, name)
		removed = removed || err == nil
	}
	if removed && err == nil {
		mark, _ := json.Marshal(struct {
			At time.Time `json:"at"`
		}{now.UTC()})
		err = s.Folder.Put(ctx, run.ID, runfolder.Swept, mark)
	}
	return removed, err
}

// kept says whether the sweep leaves a file: an index, NOTES.md, a waiting erasure or its own mark.
func kept(name string) bool {
	base := path.Base(name)
	return base == index.Name || base == runfolder.Notes || name == runfolder.Pending || name == runfolder.Swept
}

// due says whether a resolved run's period has passed: its last event, the moment it ended, plus its days or
// the least days, whichever is longer.
func (s Sweep) due(run store.Run, now time.Time) (bool, error) {
	found, err := s.Runs.Events(run.ID, 0)
	if err != nil || len(found) == 0 {
		return false, err
	}
	last := found[len(found)-1].Timestamp.Time
	return now.After(last.Add(time.Duration(max(DaysOf(run.Plan), s.least)) * day)), nil
}

// DaysOf is the period a run's plan sets in runFolderDays, else DefaultDays.
func DaysOf(raw json.RawMessage) int {
	var kept struct {
		RunFolderDays int `json:"runFolderDays"`
	}
	if json.Unmarshal(raw, &kept) != nil || kept.RunFolderDays <= 0 {
		return DefaultDays
	}
	return kept.RunFolderDays
}
