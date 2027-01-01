package sqlstore_test

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
)

const (
	docColumn   = "doc"
	outboxTable = "outbox"
)

// docTables are the tables that keep a JSON document, and the column it is in.
func docTables() map[string]string {
	return map[string]string{
		"runs": docColumn, "steps": docColumn, "events": docColumn, "operations": docColumn, "approvals": docColumn,
		outboxTable: docColumn, "cards": docColumn, "memory_records": "body",
	}
}

// seeded is an embedded store holding one of every record, and a second handle on its file to break it from outside.
func seeded(t *testing.T) (*embedded.Store, *sql.DB) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "baori.db")
	s, err := embedded.Open(context.Background(), path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	at := time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC)
	for _, err := range []error{
		s.CreateRun(store.Run{ID: "r", Status: store.RunWaiting, Created: at}),
		s.SaveStep("r", "a", store.StepResult{Status: "done"}),
		s.CreateOperation(store.Operation{ID: "o", RunID: "r", Status: store.OpPending}),
		s.CreateApproval(store.Approval{
			ID: "ap", RunID: "r", Status: store.ApprovalPending, Approvers: []string{"a"}, Count: 1,
		}),
		s.SaveOutbox(store.Message{}),
		s.SaveCard(store.Card{ApprovalID: "ap", Connection: "c", Revision: 1}),
		s.SaveRepeat(store.Repeat{Scope: "s", Key: "k", RunID: "r", Expires: at.Add(time.Hour)}),
		s.TagSubject("r", "sub"),
	} {
		if err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	if _, err := s.AppendEvent("r", store.Event{Type: "RUN_STARTED"}); err != nil {
		t.Fatalf("event: %v", err)
	}
	if _, err := s.Memory(embedded.Name).PutIfVersion(context.Background(), wire.Put{Key: memoryKey()}); err != nil {
		t.Fatalf("memory: %v", err)
	}
	raw, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatalf("raw: %v", err)
	}
	t.Cleanup(func() { _ = raw.Close() })
	return s, raw
}

func memoryKey() wire.Key {
	return wire.Key{Tenant: "t", Memory: "m", SubjectKind: "k", SubjectDigest: "d"}
}

func exec(t *testing.T, raw *sql.DB, statement string) {
	t.Helper()
	if _, err := raw.ExecContext(context.Background(), statement); err != nil {
		t.Fatalf("%s: %v", statement, err)
	}
}

func failed(t *testing.T, calls map[string]error) {
	t.Helper()
	for name, err := range calls {
		if err == nil || errors.Is(err, store.ErrNotFound) {
			t.Errorf("%s gave %v, want the failure", name, err)
		}
	}
}

func TestADocumentTheStoreCannotReadIsAnErrorNeverAnEmptyRecord(t *testing.T) {
	s, raw := seeded(t)
	for table, column := range docTables() {
		exec(t, raw, `UPDATE `+table+` SET `+column+` = '{'`)
	}
	exec(t, raw, `UPDATE repeats SET digest = 'x', expires = 'soon'`)
	exec(t, raw, `UPDATE operations SET status = 'sent'`)
	at := time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC)
	exec(t, raw, `INSERT INTO buckets (id, full_at) VALUES ('`+bucketOf("b")+`', 'soon')`)
	calls := map[string]error{}
	_, calls["bucket"] = s.TakeToken(store.Take{ID: "b", Burst: 1, Now: at})
	_, calls["runs"] = s.Runs("")
	_, _, calls["load"] = s.LoadRun("r")
	_, calls["events"] = s.Events("r", 0)
	_, calls["unresolved"] = s.Unresolved("r")
	_, calls["approval"] = s.Approval("ap")
	_, calls["pending"] = s.PendingApprovals()
	_, calls["answer"] = s.AnswerApproval("ap", store.Answer{By: "a", Revision: 1, Decision: store.ApprovalApproved})
	_, calls["outbox"] = s.Outbox()
	_, calls["cards"] = s.Cards("ap")
	_, _, calls["repeat"] = s.Repeat("s", "k", at)
	_, calls["about"] = s.RunsAbout("sub")
	calls["settle"] = s.UpdateOperation("o", store.Outcome{})
	calls["erase"] = s.EraseContent("r")
	_, _, calls["get"] = s.Memory(embedded.Name).Get(context.Background(), memoryKey())
	_, calls["list"] = s.Memory(embedded.Name).ListSubject(context.Background(),
		wire.Subject{Tenant: "t", SubjectKind: "k", SubjectDigest: "d"})
	failed(t, calls)
}

// An answered approval whose record does not read is an error, so no waiting run is passed over in silence.
func TestAnAnsweredApprovalThatDoesNotReadIsAnError(t *testing.T) {
	s, raw := seeded(t)
	exec(t, raw, `UPDATE runs SET status = 'waiting'`)
	exec(t, raw, `UPDATE approvals SET status = 'approved', doc = '{'`)
	if found, _, err := s.AnsweredApprovals(time.Now(), 0, 1); err == nil {
		t.Fatalf("got %v and no error", found)
	}
}

func bucketOf(id string) string {
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:])
}

func TestAWriteTheDatabaseRefusesIsAnErrorAndNothingIsKept(t *testing.T) {
	s, raw := seeded(t)
	for _, table := range []string{
		"runs", "steps", "events", "operations", "claims", "approvals", outboxTable, "repeats", "cards", "subjects",
		"memory_records", "buckets",
	} {
		for _, verb := range []string{"INSERT", "UPDATE", "DELETE"} {
			exec(t, raw, `CREATE TRIGGER refuse_`+verb+`_`+table+` BEFORE `+verb+` ON `+table+
				` BEGIN SELECT RAISE(FAIL, 'refused'); END`)
		}
	}
	ctx := context.Background()
	calls := map[string]error{
		"create refused":   s.CreateRun(store.Run{ID: "r2"}),
		"update refused":   s.UpdateRun(store.Run{ID: "r", Status: store.RunCompleted}),
		"step refused":     s.SaveStep("r", "b", store.StepResult{}),
		"op":               s.CreateOperation(store.Operation{ID: "o2", RunID: "r"}),
		"settle":           s.UpdateOperation("o", store.Outcome{}),
		"approval refused": s.CreateApproval(store.Approval{ID: "ap2", RunID: "r"}),
		"outbox refused":   s.SaveOutbox(store.Message{}),
		"card":             s.SaveCard(store.Card{ApprovalID: "ap", Connection: "c", Revision: 2}),
		"repeat":           s.SaveRepeat(store.Repeat{Scope: "s", Key: "k2", RunID: "r"}),
		"tag":              s.TagSubject("r", "other"),
		"erase":            s.EraseContent("r"),
	}
	_, calls["append"] = s.AppendEvent("r", store.Event{})
	_, calls["claim"] = s.ClaimUnique("t", []string{"k"}, "o")
	_, _, calls["claim repeat"] = s.ClaimRepeat(store.Repeat{Scope: "s", Key: "k3"}, time.Now())
	_, calls["take"] = s.TakeToken(store.Take{ID: "b", Burst: 1, Now: time.Now(), Spend: true})
	_, calls["answer"] = s.AnswerApproval("ap", store.Answer{By: "a", Revision: 1, Decision: store.ApprovalApproved})
	_, _, calls["expire"] = s.ExpireApproval("ap", time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC))
	_, calls["first put"] = s.Memory(embedded.Name).PutIfVersion(ctx, wire.Put{Key: wire.Key{Tenant: "t2"}})
	_, calls["next put"] = s.Memory(embedded.Name).PutIfVersion(ctx, wire.Put{Key: memoryKey(), Expected: 1})
	_, calls["delete"] = s.Memory(embedded.Name).Delete(ctx, memoryKey())
	failed(t, calls)
}

func TestARecordThatCannotBeWrittenAsJSONIsRefusedBeforeTheDatabase(t *testing.T) {
	s, _ := seeded(t)
	odd := map[string]any{"x": make(chan int)}
	beyond := time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)
	calls := map[string]error{
		"create refused":   s.CreateRun(store.Run{ID: "r2", Input: odd}),
		"update refused":   s.UpdateRun(store.Run{ID: "r", Input: odd}),
		"step refused":     s.SaveStep("r", "b", store.StepResult{Output: odd}),
		"op":               s.CreateOperation(store.Operation{ID: "o2", RunID: "r", Created: beyond}),
		"approval refused": s.CreateApproval(store.Approval{ID: "ap2", RunID: "r", Shows: odd}),
		"outbox refused":   s.SaveOutbox(store.Message{Created: beyond}),
	}
	_, calls["append"] = s.AppendEvent("r", store.Event{Value: odd})
	_, calls["put"] = s.Memory(embedded.Name).PutIfVersion(context.Background(),
		wire.Put{Key: memoryKey(), Expected: 1, Body: wire.Body{Fields: odd}})
	failed(t, calls)
}
