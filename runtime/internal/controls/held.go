package controls

import (
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// HeldRun is a held run as the release screen lists it.
type HeldRun struct {
	ID      string    `json:"id"`
	Agent   string    `json:"agent"`
	Status  string    `json:"status"`
	Created time.Time `json:"created,omitzero"`
}

// runLister reads runs by status a bounded page at a time, oldest first, by the status index.
type runLister interface {
	LapsedRuns(status string, now time.Time, after int64, limit int) ([]string, int64, error)
	LoadRun(runID string) (store.Run, []store.StepResult, error)
}

// pageLimit bounds one page of runs the operator reads: the held runs listed and each page counted of the queued.
const pageLimit = 100

// held lists the oldest held runs, at most one page, and counts the runs queued for later a page at a time. A store
// that cannot list runs by status gives none.
func (s *Service) heldRuns() ([]HeldRun, int, error) {
	runs, ok := s.store.(runLister)
	if !ok {
		return nil, 0, nil
	}
	now := s.clock.Now()
	ids, _, err := runs.LapsedRuns(store.RunHeld, now, 0, pageLimit)
	if err != nil {
		return nil, 0, fmt.Errorf("listing the held runs: %w", err)
	}
	held := make([]HeldRun, 0, len(ids))
	for _, id := range ids {
		run, _, err := runs.LoadRun(id)
		if err == nil && run.Status == store.RunHeld {
			held = append(held, HeldRun{ID: run.ID, Agent: run.Agent, Status: run.Status, Created: run.Created})
		}
	}
	queued := 0
	for after := int64(0); ; {
		page, last, err := runs.LapsedRuns(store.RunQueued, now, after, pageLimit)
		if err != nil {
			return held, queued, fmt.Errorf("counting the queued runs: %w", err)
		}
		queued += len(page)
		if len(page) < pageLimit {
			return held, queued, nil
		}
		after = last
	}
}
