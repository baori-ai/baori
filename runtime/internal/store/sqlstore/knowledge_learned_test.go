package sqlstore_test

import (
	"context"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
)

// @obligation AC-33
// TestALearnedDocumentKeepsItsLearningBlockInTheVersion14Columns stores a learned document and finds its state,
// lesson, approver, evidence and entry version in the learned columns, and its passages carrying the block.
func TestALearnedDocumentKeepsItsLearningBlockInTheVersion14Columns(t *testing.T) {
	ctx, s := context.Background(), open(t)
	defer func() { _ = s.Close() }()
	block := &wire.Learning{
		State: "waiting", Origin: "learned", Lesson: "L-2", ApprovedBy: "ops-lead", Evidence: []string{"seen"},
		EntryVersion: 2,
	}
	const rule = "rule"
	passage := wire.Passage{Text: "refunds need a manager", Address: rule, Document: rule, Learning: block}
	doc := wire.Document{
		Set: markerSet, Source: "learned", Document: rule, Version: "2", Learning: block,
		Passages: []wire.Passage{passage},
	}
	if _, _, err := s.Knowledge("run-database").StoreDocument(ctx, "default", doc); err != nil {
		t.Fatal(err)
	}
	db, _, _ := s.TableParts()
	var state, lesson, approver, evidence string
	var version int
	err := db.QueryRowContext(ctx, `SELECT state, lesson, approved_by, evidence, entry_version FROM knowledge_documents
		WHERE document = 'rule'`).Scan(&state, &lesson, &approver, &evidence, &version)
	if err != nil || state+lesson+approver+evidence != `waitingL-2ops-lead["seen"]` || version != 2 {
		t.Errorf("the learned columns hold %s %s %s %s %d (%v)", state, lesson, approver, evidence, version, err)
	}
	found, err := s.Knowledge("run-database").SearchWords(ctx, wire.Search{
		Tenant: "default", Set: markerSet,
		Words: "manager",
	})
	if err != nil || len(found) != 1 || found[0].Learning == nil || found[0].Learning.Lesson != "L-2" {
		t.Errorf("the passage came back as %+v (%v)", found, err)
	}
}
