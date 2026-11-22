package sqlstore_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
)

// unsynced is a store over a full schema whose step to put a write on disk always fails, so a write that waits for
// the disk is refused and a write that goes with the next group commit is kept.
func unsynced(t *testing.T) *sqlstore.Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "baori.db")
	made, err := embedded.Open(context.Background(), path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	_ = made.Close()
	s, err := sqlstore.New(context.Background(), rawOver(t, path), "unsynced", sqlstore.Dialect{
		Steps: [][]string{{}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}}, Sync: `SELECT missing FROM no_disk`,
	})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestRL219dAConfirmedActionWaitsForTheDiskAndOtherProgressGoesWithTheNextCommit(t *testing.T) {
	s := unsynced(t)
	if err := s.CreateRun(store.Run{ID: "r"}); err != nil {
		t.Fatalf("a run is progress and needs no disk wait, got %v", err)
	}
	if _, err := s.AppendEvent("r", store.Event{Type: "run.started"}); err != nil {
		t.Fatalf("an event is progress and needs no disk wait, got %v", err)
	}
	expires := time.Now().Add(time.Hour)
	confirmed := map[string]error{
		"approval": s.CreateApproval(store.Approval{ID: "a", RunID: "r"}),
		"saved":    s.SaveRepeat(store.Repeat{Scope: "s", Key: "k", RunID: "r", Expires: expires}),
	}
	_, _, claimed := s.ClaimRepeat(store.Repeat{Scope: "s", Key: "k2", RunID: "r", Expires: expires}, time.Now())
	confirmed["claim"] = claimed
	for name, err := range confirmed {
		if !errors.Is(err, sqlstore.ErrWrite) {
			t.Errorf("%s: a confirmed action must be on disk before it is acknowledged, got %v", name, err)
		}
	}
}
