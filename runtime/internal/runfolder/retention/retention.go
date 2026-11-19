// Package retention removes the working files of run folders once their period has passed (section 7, B22): a run
// that finished keeps them for the period after it finished, 14 days by default; a failed or parked run keeps them
// until it is resolved, its status leaving failed or parked, and then for the same period. The daily sweep runs it on
// the guard's clock. INDEX.md and NOTES.md stay: they follow the run record's own retention.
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

// Sweep removes the folders of the resolved runs whose period has passed.
type Sweep struct {
	Folder runfolder.Folder
	Runs   Runs
	Now    func() time.Time
}

// Run removes every folder whose period has passed and gives the runs it removed. A folder that cannot be removed is
// named in the error, and the sweep goes on with the others.
func (s Sweep) Run(ctx context.Context) ([]string, error) {
	now := s.Now()
	var removed []string
	var failed []error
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
// INDEX.md files and NOTES.md stay: they follow the run record's own retention.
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
		if kept := path.Base(name); kept == index.Name || kept == runfolder.Notes {
			continue
		}
		err = s.Folder.Remove(ctx, run.ID, name)
		removed = removed || err == nil
	}
	return removed, err
}

// due says whether a resolved run's period has passed: its last event, the moment it ended, plus its days.
func (s Sweep) due(run store.Run, now time.Time) (bool, error) {
	found, err := s.Runs.Events(run.ID, 0)
	if err != nil || len(found) == 0 {
		return false, err
	}
	last := found[len(found)-1].Timestamp.Time
	return now.After(last.Add(time.Duration(DaysOf(run.Plan)) * day)), nil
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
