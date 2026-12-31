package sqlstore_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	memoryconformance "github.com/baori-ai/baori/runtime/internal/memory/conformance"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/conformance"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
)

func open(t *testing.T) *embedded.Store {
	t.Helper()
	s, err := embedded.Open(context.Background(), filepath.Join(t.TempDir(), "baori.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	return s
}

func TestAC1TheSharedSQLStorePassesTheStoreSuite(t *testing.T) {
	conformance.Store(t, conformance.Harness{Fresh: func(t *testing.T) store.Store {
		t.Helper()
		return open(t)
	}})
}

func TestAC19TheSharedSQLMemoryRecordsPassTheDriverSuite(t *testing.T) {
	memoryconformance.Driver(t, memoryconformance.Harness{Fresh: func() wire.Driver {
		s := open(t)
		t.Cleanup(func() { _ = s.Close() })
		return s.Memory(embedded.Name)
	}})
}

func closed(t *testing.T) *embedded.Store {
	t.Helper()
	s := open(t)
	if err := s.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if err := s.Close(); err == nil {
		t.Fatalf("a second close gave no error")
	}
	return s
}

// TestEveryCallOnAClosedStoreFailsWithAnError checks that no call answers as if it succeeded once the store is gone.
func TestEveryCallOnAClosedStoreFailsWithAnError(t *testing.T) {
	s := closed(t)
	at := time.Now()
	calls := map[string]error{
		"create":   s.CreateRun(store.Run{ID: "r"}),
		"update":   s.UpdateRun(store.Run{ID: "r"}),
		"step":     s.SaveStep("r", "a", store.StepResult{}),
		"op":       s.CreateOperation(store.Operation{ID: "o"}),
		"settle":   s.UpdateOperation("o", store.Outcome{}),
		"approval": s.CreateApproval(store.Approval{ID: "a"}),
		"outbox":   s.SaveOutbox(store.Message{}),
		"card":     s.SaveCard(store.Card{}),
		"repeat":   s.SaveRepeat(store.Repeat{}),
		"tag":      s.TagSubject("r", "s"),
		"erase":    s.EraseContent("r"),
	}
	_, calls["runs"] = s.Runs("")
	_, _, calls["load"] = s.LoadRun("r")
	_, calls["append"] = s.AppendEvent("r", store.Event{})
	_, calls["events"] = s.Events("r", 0)
	_, calls["unresolved"] = s.Unresolved("r")
	_, calls["claim"] = s.ClaimUnique("t", nil, "o")
	_, calls["answer"] = s.AnswerApproval("a", store.Answer{})
	_, calls["read"] = s.Approval("a")
	_, calls["pending"] = s.PendingApprovals()
	_, _, calls["answered"] = s.AnsweredApprovals(time.Now(), 0, 1)
	_, _, calls["expire"] = s.ExpireApproval("a", at)
	_, _, calls["nudge"] = s.NudgeApproval("a", at)
	_, calls["outboxes"] = s.Outbox()
	_, calls["cards"] = s.Cards("a")
	_, _, calls["repeated"] = s.Repeat("s", "k", at)
	_, calls["about"] = s.RunsAbout("s")
	_, calls["version"] = s.Version(context.Background())
	for name, err := range calls {
		if err == nil || errors.Is(err, store.ErrNotFound) {
			t.Errorf("%s on a closed store gave %v", name, err)
		}
	}
	closedMemory(t, s)
}

func closedMemory(t *testing.T, s *embedded.Store) {
	t.Helper()
	ctx, m := context.Background(), s.Memory(embedded.Name)
	calls := map[string]error{}
	_, _, calls["get"] = m.Get(ctx, wire.Key{})
	_, calls["put"] = m.PutIfVersion(ctx, wire.Put{})
	_, calls["delete"] = m.Delete(ctx, wire.Key{})
	_, calls["subject"] = m.DeleteSubject(ctx, wire.Subject{})
	_, calls["list"] = m.ListSubject(ctx, wire.Subject{})
	_, calls["scan"] = m.ScanExpired(ctx, wire.Scan{})
	_, calls["count"] = m.Count(ctx, wire.CountOf{})
	for name, err := range calls {
		if err == nil {
			t.Errorf("memory %s on a closed store gave no error", name)
		}
	}
}

func TestAC36APutExpectingAVersionOfAMissingRecordIsAConflictAtVersionZero(t *testing.T) {
	s := open(t)
	defer func() { _ = s.Close() }()
	put := wire.Put{Key: wire.Key{Tenant: "t", Memory: "m", SubjectKind: "k", SubjectDigest: "d"}, Expected: 3}
	got, err := s.Memory(embedded.Name).PutIfVersion(context.Background(), put)
	if err != nil || got != (wire.PutResult{Outcome: wire.OutcomeConflict}) {
		t.Fatalf("got %+v (%v), want a conflict at version zero", got, err)
	}
}
