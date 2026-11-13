package embedded_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/schema"
)

func version(t *testing.T, s *embedded.Store) int {
	t.Helper()
	found, err := s.Version(context.Background())
	if err != nil {
		t.Fatalf("reading the version: %v", err)
	}
	return found
}

func TestAC12AFirstStartCreatesTheFileOwnerOnlyAtTheCurrentVersion(t *testing.T) {
	path := pathIn(t)
	s := open(t, path)
	defer func() { _ = s.Close() }()
	if got := version(t, s); got != s.Current() || got < 1 {
		t.Fatalf("a fresh store is at version %d, want %d", got, s.Current())
	}
	if err := s.CreateRun(store.Run{ID: "r1"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	for _, name := range []string{path, path + "-wal", path + ".lock"} {
		if info, err := os.Stat(name); err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("%s is %v (%v), want owner-only", name, info, err)
		}
	}
	if info, err := os.Stat(filepath.Dir(path)); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("the folder is %v (%v), want owner-only", info, err)
	}
}

func TestAC4AC25AnOlderStoreIsBackedUpThenMigratedForward(t *testing.T) {
	path := pathIn(t)
	older, err := embedded.OpenAt(context.Background(), path, 1)
	if err != nil {
		t.Fatalf("opening at version 1: %v", err)
	}
	if err := older.CreateRun(store.Run{ID: "r1"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := older.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	s := open(t, path)
	defer func() { _ = s.Close() }()
	if got := version(t, s); got != s.Current() {
		t.Fatalf("the migrated store is at %d, want %d", got, s.Current())
	}
	if info, err := os.Stat(embedded.BackupPath(path, 1)); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("the backup before the migration is %v (%v)", info, err)
	}
	if _, _, err := s.LoadRun("r1"); err != nil {
		t.Fatalf("the run from before the migration: %v", err)
	}
}

func TestAC4AStoreAheadOfThisGuardIsRefusedAndLeftAsItIs(t *testing.T) {
	path := pathIn(t)
	newer, err := embedded.OpenAhead(context.Background(), path)
	if err != nil {
		t.Fatalf("opening ahead: %v", err)
	}
	if err := newer.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	before, _ := os.ReadFile(filepath.Clean(path))
	_, err = embedded.Open(context.Background(), path)
	if !errors.Is(err, schema.ErrAhead) || !strings.Contains(err.Error(), "run the newer guard") {
		t.Fatalf("a newer store gave %v", err)
	}
	if after, _ := os.ReadFile(filepath.Clean(path)); string(after) != string(before) {
		t.Fatalf("the refused store was rewritten")
	}
}

func TestAC3ASecondGuardOnTheSameFileIsRefusedByTheLock(t *testing.T) {
	path := pathIn(t)
	s := open(t, path)
	defer func() { _ = s.Close() }()
	_, err := embedded.Open(context.Background(), path)
	var held *embedded.HeldError
	if !errors.As(err, &held) || !strings.Contains(err.Error(), "held by another guard") {
		t.Fatalf("a second guard gave %v", err)
	}
}

func TestAC3ACorruptHeaderStopsWithASentenceAndNeverStartsEmpty(t *testing.T) {
	path := pathIn(t)
	s := open(t, path)
	if err := s.CreateRun(store.Run{ID: "r1"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	file, err := os.OpenFile(filepath.Clean(path), os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatalf("opening: %v", err)
	}
	_, err = file.WriteAt([]byte("this is not a database header"), 0)
	if errors.Join(err, file.Close()) != nil {
		t.Fatalf("corrupting: %v", err)
	}
	data, _ := os.ReadFile(filepath.Clean(path))
	_, err = embedded.Open(context.Background(), path)
	if !errors.Is(err, embedded.ErrUnreadable) || !strings.Contains(err.Error(), "restore a backup") {
		t.Fatalf("a corrupt header gave %v", err)
	}
	if after, _ := os.ReadFile(filepath.Clean(path)); string(after) != string(data) {
		t.Fatalf("the corrupt store was rewritten")
	}
}

func TestAC3CommittedRecordsSurviveATornTail(t *testing.T) {
	path := pathIn(t)
	s := open(t, path)
	for _, id := range []string{"r1", "r2"} {
		if err := s.CreateRun(store.Run{ID: id}); err != nil {
			t.Fatalf("create: %v", err)
		}
	}
	s.Abandon()
	wal, err := os.OpenFile(filepath.Clean(path+"-wal"), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatalf("opening the log: %v", err)
	}
	_, _ = wal.WriteString("a torn half-written frame")
	_ = wal.Close()
	again := open(t, path)
	defer func() { _ = again.Close() }()
	if runs, err := again.Runs(""); err != nil || len(runs) != 2 {
		t.Fatalf("after the torn tail the runs are %+v (%v)", runs, err)
	}
}

func TestAC21AnAnswerTheStoreCannotWriteIsRefusedAndStaysPending(t *testing.T) {
	s := open(t, pathIn(t))
	defer func() { _ = s.Close() }()
	if err := s.CreateApproval(store.Approval{
		ID: "ap_1", RunID: "r1", Approvers: []string{"a"}, Count: 1,
		Status: store.ApprovalPending,
	}); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := s.ReadOnly(true); err != nil {
		t.Fatalf("read only: %v", err)
	}
	_, err := s.AnswerApproval("ap_1", store.Answer{By: "ann", Revision: 1, Decision: store.ApprovalApproved})
	if err == nil || !strings.Contains(err.Error(), "was not saved") || !strings.Contains(err.Error(), "still pending") {
		t.Fatalf("an answer the store could not write gave %v", err)
	}
	if err := s.ReadOnly(false); err != nil {
		t.Fatalf("writable: %v", err)
	}
	if got, err := s.Approval("ap_1"); err != nil || got.Status != store.ApprovalPending {
		t.Fatalf("after the refused answer the approval is %+v (%v)", got, err)
	}
}
