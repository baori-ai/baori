package rewrite_test

import (
	"context"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/rewrite"
)

func signed() rewrite.Signed {
	return rewrite.Signed{
		Approved: []learning.Lesson{lessonOf(l1, digital), lessonOf(l2, shipping)},
		Refused:  []learning.Lesson{lessonOf("L-9", gifts)},
	}
}

// @obligation AC-70
// TestEveryRewriteGuardFailsClosed gives three bad rewrites: one drops an approved lesson, one drops an old entry no
// lesson named, one brings back a refused lesson. Each fails its check, the approved lessons go in as plain separate
// entries, live, and lesson.rewrite_failed is reported for each approved lesson with the check.
func TestEveryRewriteGuardFailsClosed(t *testing.T) {
	bad := map[string]*rewrite.Proposal{
		rewrite.CheckFindable: {Set: set, Documents: []rewrite.Doc{
			{ID: refundsDoc, Text: oldText + " " + digital, Lessons: []string{l1}},
		}},
		rewrite.CheckDropped: {Set: set, Documents: []rewrite.Doc{
			{ID: refundsDoc, Text: digital + " " + shipping, Lessons: []string{l1, l2}},
		}},
		rewrite.CheckRefused: {Set: set, Documents: []rewrite.Doc{
			{ID: refundsDoc, Text: oldText + " " + digital + " " + shipping + " " + gifts, Lessons: []string{l1, l2}},
		}},
	}
	for check, proposal := range bad {
		t.Run(check, func(t *testing.T) {
			w := newWorld(t)
			w.expectFellBack(t, w.write(t, signed(), proposal), check)
		})
	}
}

func (w *world) expectFellBack(t *testing.T, summary rewrite.Summary, check string) {
	t.Helper()
	if summary.Rewritten || summary.Check != check {
		t.Fatalf("the rewrite went %v with check %q, want it refused by %s", summary.Rewritten, summary.Check, check)
	}
	if len(summary.Placed) != 2 || !summary.Placed[0].Plain || summary.Placed[0].Document != "lesson-L-1" {
		t.Fatalf("the lessons were placed %+v", summary.Placed)
	}
	expect(t, w.live(t, digital) && w.live(t, shipping), "the plain entries are not live")
	expect(t, w.live(t, oldText) && !w.live(t, gifts), "the old entry went, or the refused lesson is live")
	got := w.failedChecks()
	expect(t, got[l1] == check && got[l2] == check && len(got) == 2, "lesson.rewrite_failed reported %v", got)
	expect(t, len(w.proofs.proved) == 0, "a rewrite the code checks refused was still replayed")
}

// TestARemovalNeedsAnApprovedLesson lets a lesson take an entry away, and refuses a removal no approved lesson made.
func TestARemovalNeedsAnApprovedLesson(t *testing.T) {
	text := digital + " " + shipping
	said := &rewrite.Proposal{
		Set: set, Documents: []rewrite.Doc{{ID: "new", Text: text, Lessons: []string{l1}}},
		Removes: []rewrite.Removal{{Entry: refundsDoc, Lesson: l1}},
	}
	w := newWorld(t)
	summary := w.write(t, signed(), said)
	if !summary.Rewritten || len(summary.Removed) != 1 || w.live(t, oldText) {
		t.Fatalf("a removal an approved lesson made gave %+v", summary)
	}
	unsaid := &rewrite.Proposal{
		Set: set, Documents: said.Documents,
		Removes: []rewrite.Removal{{Entry: refundsDoc, Lesson: "L-9"}},
	}
	if failed := rewrite.Check(*unsaid, entries(t), signed()); failed == nil || failed.Check != rewrite.CheckDropped {
		t.Errorf("a removal by a refused lesson gave %v", failed)
	}
}

func entries(t *testing.T) []rewrite.Entry {
	t.Helper()
	found, err := newWorld(t).layer.Entries(context.Background(), tenant, set)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// @obligation AC-71
// TestOnlyLearnedKnowledgeIsRewritten rewrites a set holding a connected document and a learned entry: only the
// learned entry changes, every write is a version that undo takes back, and a rewrite that touches the connected
// document is refused with the document untouched.
func TestOnlyLearnedKnowledgeIsRewritten(t *testing.T) {
	w := newWorld(t)
	text := oldText + " " + digital + " " + shipping
	summary := w.write(t, signed(), &rewrite.Proposal{Set: set, Documents: []rewrite.Doc{
		{ID: refundsDoc, Text: text, Lessons: []string{l1, l2}},
	}})
	if !summary.Rewritten || len(summary.Placed) != 2 || summary.Placed[0].Version != 3 {
		t.Fatalf("the rewrite gave %+v", summary)
	}
	expect(t, len(w.layer.Versions(refOf(termsDoc))) == 1, "the connected document was versioned")
	undone, err := w.layer.Undo(context.Background(), refOf(refundsDoc), approver)
	expect(t, err == nil && undone.Version == 4, "undo gave %+v %v", undone, err)
	expect(t, undone.Provenance.State == "waiting" && !w.live(t, digital), "after undo the rewrite is still live")
	expectConnectedRefused(t)
}

func expectConnectedRefused(t *testing.T) {
	t.Helper()
	touched := newWorld(t)
	refused := touched.write(t, signed(), &rewrite.Proposal{Set: set, Documents: []rewrite.Doc{
		{ID: termsDoc, Text: termsTxt + " " + digital + " " + shipping, Lessons: []string{l1, l2}},
		{ID: refundsDoc, Text: oldText},
	}})
	expect(t, refused.Check == rewrite.CheckConnected, "a rewrite of a connected document gave %+v", refused)
	expect(t, len(touched.layer.Versions(refOf(termsDoc))) == 1, "the connected document was written")
	removal := rewrite.Proposal{Set: set, Removes: []rewrite.Removal{{Entry: termsDoc, Lesson: l1}}}
	failed := rewrite.Check(removal, entries(t), signed())
	expect(t, failed != nil && failed.Check == rewrite.CheckConnected, "a removal of a connected document gave %v", failed)
}
