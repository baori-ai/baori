package syncs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// LeftMessage is the log message of a sync this guard leaves for a guard on the store the sync writes to.
const LeftMessage = "a knowledge sync of a durable store is left as it is; a guard in live mode finishes it"

// leaves says whether a sync found running is for another guard: this guard's store keeps nothing past a restart and
// the sync writes to another one. It is then left as it stands, its checkpoint too, and named in the log once in the
// life of this process, as the sweep finds it again and again.
func (s *Service) leaves(ctx context.Context, run store.Run) bool {
	own := s.Driver.Declare()
	if own.Durable || run.KnowledgeStore == "" || run.KnowledgeStore == own.Driver {
		return false
	}
	s.mu.Lock()
	told := s.left[run.ID]
	if s.left == nil {
		s.left = map[string]bool{}
	}
	s.left[run.ID] = true
	s.mu.Unlock()
	if !told {
		s.log().LogAttrs(ctx, slog.LevelWarn, LeftMessage, slog.String("runId", run.ID),
			slog.String("set", nameOf(run.Agent)), slog.String("store", run.KnowledgeStore))
	}
	return true
}

// takeUp says whether a sync found running is this process's to resume, and gives what lets it go. One this process is
// at work on already is not, as the sweep finds it running too. It waits until no other sync of the set is being
// resumed, so the syncs a guard left of one set are gone through one at a time.
func (s *Service) takeUp(run store.Run) (func(), bool) {
	name := nameOf(run.Agent)
	s.mu.Lock()
	if s.taken[run.ID] || s.runIDs[name] == run.ID {
		s.mu.Unlock()
		return nil, false
	}
	if s.taken == nil {
		s.taken, s.turns = map[string]bool{}, map[string]*sync.Mutex{}
	}
	if s.turns[name] == nil {
		s.turns[name] = &sync.Mutex{}
	}
	s.taken[run.ID] = true
	turn := s.turns[name]
	s.mu.Unlock()
	turn.Lock()
	return func() {
		turn.Unlock()
		s.mu.Lock()
		delete(s.taken, run.ID)
		s.mu.Unlock()
	}, true
}

// startOver drops the checkpoint a sync kept for another store, and only then records this store on its run, so no
// guard ever goes on from a checkpoint of another store.
func (s *Service) startOver(ctx context.Context, run store.Run) error {
	if s.Book != nil {
		if err := s.Book.Forget(ctx, run.ID); err != nil {
			return fmt.Errorf("dropping the old checkpoint of sync run %s: %w", run.ID, err)
		}
	}
	return s.Runs.UpdateRun(run)
}

// replaced makes good a sync whose store an older guard did not record, on a guard whose store keeps nothing: a new
// sync reads the whole set in, and only then the old one ends, as failed, with the new one's id. A guard that stops
// between the two leaves the old one running, so the next start does it again.
func (s *Service) replaced(ctx context.Context, old store.Run) (Applied, error) {
	name := nameOf(old.Agent)
	set, err := s.lock(name)
	switch {
	case errors.Is(err, knowledge.ErrSyncing):
		return Applied{Run: old.ID}, err
	case err != nil:
		s.end(old, knowledge.Applied{}, err)
		return Applied{Run: old.ID}, err
	}
	defer s.unlock(name)
	run, err := s.begin(name, "resume")
	if err != nil {
		return Applied{Run: old.ID}, err
	}
	planned := knowledge.Resumed(s.Driver, set, s.sourcesOf(set), s.pricingOf(set))
	applied, err := s.applyRun(ctx, run, planned, nil, nil, 0)
	event := planned.Event(applied)
	event["trigger"] = "resume"
	s.audit(ctx, event)
	s.end(run, applied, err)
	if ctx.Err() == nil {
		s.end(old, knowledge.Applied{}, replacedBy(run.ID, err))
	}
	return Applied{Run: run.ID, Report: planned.Report, Applied: applied}, err
}

// errReplaced marks an old sync whose set a new sync read again.
var errReplaced = errors.New("an older Baori started this sync and did not record its knowledge store")

func replacedBy(runID string, failure error) error {
	again := fmt.Sprintf("so sync %s read the whole set into the fake store", runID)
	if failure != nil {
		again = fmt.Sprintf("and sync %s, which was to read the set again, failed: %s", runID, failure)
	}
	return fmt.Errorf("%w, %s. If this sync was live, sync again in live mode", errReplaced, again)
}
