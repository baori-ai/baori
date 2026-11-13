package server_test

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// remoteSite is a keyed guard started with --allow-remote, in live mode or fakes mode.
func remoteSite(t *testing.T, live bool) *site {
	t.Helper()
	folder := t.TempDir()
	path := filepath.Join(folder, "entries.json")
	if err := os.WriteFile(path, []byte(routedRefund), 0o600); err != nil {
		t.Fatal(err)
	}
	source := entries.NewSource(path)
	table, err := source.Read()
	if err != nil {
		t.Fatal(err)
	}
	source.Set(table)
	keyPath, made := keysFile(t, folder)
	s := newSiteWith(t, func(options *server.Options) {
		options.Entries = source
		options.AllowRemote = true
		options.Door = &door.Door{Keys: keys.NewStore(keyPath), Limiter: door.NewLimiter(), Live: live}
	})
	s.keys = made
	return s
}

func TestAC4AnAnswerFromAnotherMachineIsRefusedWhateverItsKey(t *testing.T) {
	for _, live := range []bool{false, true} {
		s := remoteSite(t, live)
		s.fetch(http.MethodPost, runsPath, s.keys.ops, ticketBody())
		s.engine.Wait()
		id := s.pendingID()
		for _, tc := range []struct {
			key  string
			want int
		}{{"", http.StatusUnauthorized}, {keys.DevKey, http.StatusUnauthorized}, {s.keys.desk, http.StatusForbidden}, {
			s.keys.ops, http.StatusForbidden,
		}} {
			got := fromElsewhere(s, http.MethodPost, approvePath+id, tc.key, approveBody)
			if got.Code != tc.want {
				t.Errorf("live %v, key %q: got %d %s, want %d", live, tc.key, got.Code, got.Body, tc.want)
			}
		}
		approval, err := s.store.Approval(id)
		if err != nil || approval.Status != store.ApprovalPending {
			t.Fatalf("live %v: got %+v, %v, want the approval still pending", live, approval, err)
		}
		expect(t, "the same answer here", s.fetch(http.MethodPost, approvePath+id, s.keys.ops, approveBody).status,
			http.StatusOK)
	}
}
