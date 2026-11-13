package sqlstore_test

import (
	"context"
	"database/sql"
	"math"
	"path/filepath"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
)

func knowledgeWithHandle(t *testing.T) (*sqlstore.Knowledge, *sql.DB) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "baori.db")
	s, err := embedded.Open(context.Background(), path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatalf("second handle: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return s.Knowledge(embedded.Name), db
}

func refundDocument() wire.Document {
	passage := wire.Passage{
		Text: "refund within 14 days", Address: "Refunds", Document: "refunds.md", DataClass: "internal", Untrusted: true,
	}
	return wire.Document{
		Set: "policies", Source: "folder", Document: "refunds.md", Version: "v1", Passages: []wire.Passage{passage},
	}
}

func breakWith(t *testing.T, db *sql.DB, statement string) {
	t.Helper()
	if _, err := db.ExecContext(context.Background(), statement); err != nil {
		t.Fatalf("%s: %v", statement, err)
	}
}

func TestAKnowledgeWriteTheDatabaseRefusesKeepsNothingAndSaysSo(t *testing.T) {
	ctx := context.Background()
	for name, trigger := range map[string]string{
		"document": `CREATE TRIGGER refuse BEFORE INSERT ON knowledge_documents BEGIN SELECT RAISE(ABORT, 'no'); END`,
		"passage":  `CREATE TRIGGER refuse BEFORE INSERT ON knowledge_passages BEGIN SELECT RAISE(ABORT, 'no'); END`,
	} {
		k, db := knowledgeWithHandle(t)
		breakWith(t, db, trigger)
		if _, _, err := k.StoreDocument(ctx, "t", refundDocument()); err == nil {
			t.Errorf("a refused %s insert answered as stored", name)
		}
		if counted, _ := k.Count(ctx, wire.Scope{Tenant: "t"}); counted.Documents != 0 {
			t.Errorf("a refused %s insert kept %+v", name, counted)
		}
	}
}

func TestAKnowledgeDeleteTheDatabaseRefusesKeepsTheDocument(t *testing.T) {
	ctx := context.Background()
	k, db := knowledgeWithHandle(t)
	if _, _, err := k.StoreDocument(ctx, "t", refundDocument()); err != nil {
		t.Fatal(err)
	}
	breakWith(t, db, `CREATE TRIGGER refuse BEFORE DELETE ON knowledge_documents BEGIN SELECT RAISE(ABORT, 'no'); END`)
	if _, err := k.DeleteDocument(ctx, wire.Scope{Tenant: "t"}, "refunds.md"); err == nil {
		t.Fatalf("a refused delete answered as done")
	}
	if counted, _ := k.Count(ctx, wire.Scope{Tenant: "t"}); counted.Documents != 1 {
		t.Fatalf("a refused delete left %+v", counted)
	}
}

func TestAPassageThatCannotBeEncodedOrReadIsAnError(t *testing.T) {
	ctx := context.Background()
	k, db := knowledgeWithHandle(t)
	broken := refundDocument()
	nan := math.NaN()
	broken.Passages[0].Score = &nan
	if _, _, err := k.StoreDocument(ctx, "t", broken); err == nil {
		t.Fatalf("a passage that cannot be encoded was stored")
	}
	if _, _, err := k.StoreDocument(ctx, "t", refundDocument()); err != nil {
		t.Fatal(err)
	}
	breakWith(t, db, `UPDATE knowledge_passages SET body = '{'`)
	if _, err := k.SearchWords(ctx, wire.Search{Tenant: "t", Set: "policies", Words: "refund"}); err == nil {
		t.Fatalf("a passage that cannot be read was given back")
	}
}
