package rewrite_test

import (
	"context"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/learning/rewrite"
)

func passing() *rewrite.Proposal {
	return &rewrite.Proposal{Set: set, Documents: []rewrite.Doc{
		{ID: refundsDoc, Text: oldText + " " + digital, Lessons: []string{l1}},
		{ID: "shipping", Text: shipping, Lessons: []string{l2}},
		{ID: "notes", Text: "Kept as it was."},
	}}
}

// @obligation AC-72
// TestTheApproverGetsWhereEachLessonWent writes a passing rewrite: the proof ran again on the result for every
// approved lesson, with the rewritten documents in place, and the summary names each lesson's document, entry and
// version, in words a person reads too.
func TestTheApproverGetsWhereEachLessonWent(t *testing.T) {
	w := newWorld(t)
	summary := w.write(t, signed(), passing())
	if !summary.Rewritten || summary.Check != "" || len(summary.Proofs) != 2 || !summary.Proofs[1].Passed {
		t.Fatalf("the summary is %+v", summary)
	}
	if len(w.proofs.proved) != 2 || len(w.proofs.proved[0].Knowledge) != 3 {
		t.Fatalf("the proof ran on %+v, want the three rewritten documents", w.proofs.proved)
	}
	expectPlaced(t, summary.Placed, map[string]string{l1: refundsDoc, l2: "shipping"})
	expectLines(t, summary.Text(), "was rewritten and the proof ran again", "Lesson L-1 went into policies/refunds",
		"Lesson L-2 went into policies/shipping, version 2.")
	expect(t, w.live(t, digital) && w.live(t, shipping), "the result is not live at once")
}

func expectPlaced(t *testing.T, placed []rewrite.Placed, want map[string]string) {
	t.Helper()
	for _, p := range placed {
		expect(t, want[p.Lesson] == p.Document && p.Entry == refOf(p.Document).ID(), "lesson %s went to %+v", p.Lesson, p)
		expect(t, p.Version >= 1 && !p.Plain, "lesson %s was placed %+v", p.Lesson, p)
	}
}

func expectLines(t *testing.T, text string, lines ...string) {
	t.Helper()
	for _, line := range lines {
		expect(t, strings.Contains(text, line), "the summary text misses %q:\n%s", line, text)
	}
}

// TestAProofThatFailsOnTheResultFallsBackToPlainEntries replays the result and falls back when it does not pass.
func TestAProofThatFailsOnTheResultFallsBackToPlainEntries(t *testing.T) {
	w := newWorld(t)
	w.proofs.fail = true
	summary := w.write(t, signed(), passing())
	if summary.Rewritten || summary.Check != rewrite.CheckProof || len(summary.Placed) != 2 {
		t.Fatalf("the summary is %+v", summary)
	}
	if text := summary.Text(); !strings.Contains(text, "failed the proof check") {
		t.Errorf("the text is %s", text)
	}
	broken := newWorld(t)
	broken.proofs.err = errDown
	if got := broken.write(t, signed(), passing()); got.Check != rewrite.CheckProof {
		t.Errorf("a proof that could not run gave %+v", got)
	}
	none := newWorld(t)
	if got := none.write(t, signed(), nil); got.Rewritten || len(got.Placed) != 2 || !got.Placed[1].Plain {
		t.Errorf("no proposal gave %+v", got)
	}
}

// TestAFailedWriteLeavesItsLessonWaitingAndUnplaced makes a store and an approval fail.
func TestAFailedWriteLeavesItsLessonWaitingAndUnplaced(t *testing.T) {
	w := newWorld(t)
	w.layer.FailStore["shipping"] = true
	w.layer.FailApprove[refundsDoc] = true
	summary := w.write(t, signed(), passing())
	if len(summary.Placed) != 0 || len(summary.Failed) != 2 {
		t.Fatalf("the summary is %+v", summary)
	}
	if w.live(t, digital) {
		t.Error("an entry whose approval failed is readable")
	}
	if text := summary.Text(); !strings.Contains(text, "Lesson L-2 was not written and waits to be tried again") {
		t.Errorf("the text is %s", text)
	}
	removing := newWorld(t)
	removing.layer.FailApprove[refundsDoc] = true
	proposal := &rewrite.Proposal{Set: set, Documents: []rewrite.Doc{
		{ID: "new", Text: digital + " " + shipping, Lessons: []string{l1, l2}},
	}, Removes: []rewrite.Removal{{Entry: refundsDoc, Lesson: l1}, {Entry: "gone", Lesson: l2}}}
	got := removing.write(t, signed(), proposal)
	if len(got.Failed) != 1 || len(got.Removed) != 1 || !strings.Contains(got.Text(), "took away policies/gone") {
		t.Errorf("a failed switch off gave %+v", got)
	}
}

type brokenReader struct{}

func (brokenReader) Entries(context.Context, string, string) ([]rewrite.Entry, error) {
	return nil, errDown
}

// TestWriteNamesAReadAndAReportThatFail fails the read of the set and the report of a failed rewrite.
func TestWriteNamesAReadAndAReportThatFail(t *testing.T) {
	w := newWorld(t)
	w.r.Reader = brokenReader{}
	if _, err := w.r.Write(context.Background(), rewrite.Request{Tenant: tenant, Set: set}); err == nil {
		t.Error("a set that could not be read was written")
	}
	loud := newWorld(t)
	loud.emitted.err = errDown
	_, err := loud.r.Write(context.Background(), rewrite.Request{Tenant: tenant, Set: set, Signed: signed()})
	if err == nil || !strings.Contains(err.Error(), "reporting the failed rewrite of L-1") {
		t.Errorf("a report that failed gave %v", err)
	}
}
