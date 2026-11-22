package brief_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/brief"
	"github.com/baori-ai/baori/runtime/internal/learning/learningtest"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

func created() time.Time { return time.Date(2026, 11, 16, 9, 0, 0, 0, time.UTC) }

func proposed(t *testing.T, lessons *learningtest.Lessons, approvals *memory.Store, id string) {
	t.Helper()
	l := ticketLesson()
	l.ID, l.Fingerprint, l.State, l.Approval = "L-"+id, "f-"+id, learning.StateProposed, "apr-"+id
	if err := lessons.Save(context.Background(), "t", l); err != nil {
		t.Fatal(err)
	}
	err := approvals.CreateApproval(store.Approval{
		ID: "apr-" + id, RunID: "run-momo", Status: store.ApprovalPending, Approvers: []string{"approve-lessons"}, Count: 1,
		RemindAt: created().Add(3 * 24 * time.Hour), RemindAgainAt: created().Add(5 * 24 * time.Hour),
		EscalateAt: created().Add(6 * 24 * time.Hour), ExpiresAt: created().Add(7 * 24 * time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
}

// @obligation AC-81
// TestAnExpiredProposalClosesAsNotAnswered lets the 7 day deadline pass on an injected clock, with the reminders given
// at the approval's own timings, and finds the lesson not answered and no refusal kept.
func TestAnExpiredProposalClosesAsNotAnswered(t *testing.T) {
	lessons, approvals := learningtest.NewLessons(), memory.New()
	proposed(t, lessons, approvals, "one")
	answerer := brief.Answerer{Lessons: lessons, Approvals: approvals}
	ctx := context.Background()
	if _, marked, _ := approvals.NudgeApproval("apr-one", created().Add(3*24*time.Hour)); len(marked) != 1 {
		t.Errorf("the first reminder marked %v", marked)
	}
	state, err := answerer.Settle(ctx, "t", "L-one", created().Add(6*24*time.Hour))
	if err != nil || state != learning.StateProposed {
		t.Fatalf("before the deadline the lesson is %s %v", state, err)
	}
	if _, marked, _ := approvals.NudgeApproval("apr-one", created().Add(6*24*time.Hour)); len(marked) < 2 {
		t.Errorf("the later timings marked %v", marked)
	}
	state, err = answerer.Settle(ctx, "t", "L-one", created().Add(7*24*time.Hour))
	if err != nil || state != learning.StateNotAnswered {
		t.Fatalf("at the deadline the lesson is %s %v", state, err)
	}
	if refused, _ := lessons.Refused(ctx, "t", "f-one"); refused {
		t.Error("a lesson nobody answered was kept as refused")
	}
	if _, err := answerer.Settle(ctx, "t", "L-one", created().Add(8*24*time.Hour)); !errors.Is(err, brief.ErrNoLesson) {
		t.Errorf("settling twice gave %v", err)
	}
}

// @obligation AC-81
// TestAnExpiredApprovalStatusAlsoClosesTheLesson covers the sweep having expired the approval first.
func TestAnExpiredApprovalStatusAlsoClosesTheLesson(t *testing.T) {
	lessons, approvals := learningtest.NewLessons(), memory.New()
	proposed(t, lessons, approvals, "two")
	if _, done, _ := approvals.ExpireApproval("apr-two", created().Add(7*24*time.Hour)); !done {
		t.Fatal("the approval did not expire")
	}
	answerer := brief.Answerer{Lessons: lessons, Approvals: approvals}
	state, err := answerer.Settle(context.Background(), "t", "L-two", created())
	if err != nil || state != learning.StateNotAnswered {
		t.Errorf("an expired approval left the lesson %s %v", state, err)
	}
}

// @obligation AC-81
// TestAnApprovedProposalIsApprovedAndADeclinedOneIsRefusedForGood answers a proposal each way.
func TestAnApprovedProposalIsApprovedAndADeclinedOneIsRefusedForGood(t *testing.T) {
	lessons, approvals := learningtest.NewLessons(), memory.New()
	proposed(t, lessons, approvals, "yes")
	proposed(t, lessons, approvals, "no")
	proposed(t, lessons, approvals, "plain")
	answerer := brief.Answerer{Lessons: lessons, Approvals: approvals}
	ctx := context.Background()
	take := func(id, decision, comment string) {
		t.Helper()
		held, _ := approvals.Approval("apr-" + id)
		answer := store.Answer{By: "owner", Decision: decision, Comment: comment, At: created(), Revision: held.Revision}
		if _, err := approvals.AnswerApproval("apr-"+id, answer); err != nil {
			t.Fatal(err)
		}
	}
	take("yes", store.ApprovalApproved, "")
	take("no", store.ApprovalDeclined, "the policy changed")
	take("plain", store.ApprovalDeclined, "")
	want := map[string]learning.State{
		"yes": learning.StateApproved, "no": learning.StateRefused, "plain": learning.StateRefused,
	}
	for id, expected := range want {
		if state, err := answerer.Settle(ctx, "t", "L-"+id, created()); err != nil || state != expected {
			t.Errorf("%s settled to %s %v, want %s", id, state, err, expected)
		}
	}
	if refused, _ := lessons.Refused(ctx, "t", "f-no"); !refused {
		t.Error("a declined proposal was not kept as refused")
	}
}

type brokenLessons struct{ learning.LessonStore }

func (brokenLessons) Lesson(context.Context, string, string) (learning.Lesson, bool, error) {
	return learning.Lesson{}, false, errors.New("unreadable")
}

// @obligation AC-81
// TestSettlingFailsOnAnUnreadableLessonOrApproval covers the sources that can fail.
func TestSettlingFailsOnAnUnreadableLessonOrApproval(t *testing.T) {
	lessons, approvals := learningtest.NewLessons(), memory.New()
	ctx := context.Background()
	broken := brief.Answerer{Lessons: brokenLessons{lessons}, Approvals: approvals}
	if _, err := broken.Settle(ctx, "t", "L-x", created()); err == nil {
		t.Error("an unreadable lesson settled")
	}
	answerer := brief.Answerer{Lessons: lessons, Approvals: approvals}
	if _, err := answerer.Settle(ctx, "t", "L-missing", created()); !errors.Is(err, brief.ErrNoLesson) {
		t.Errorf("a missing lesson gave %v", err)
	}
	l := ticketLesson()
	l.ID, l.State, l.Approval, l.Fingerprint = "L-orphan", learning.StateProposed, "apr-none", "f-orphan"
	if err := lessons.Save(ctx, "t", l); err != nil {
		t.Fatal(err)
	}
	if _, err := answerer.Settle(ctx, "t", "L-orphan", created()); err == nil {
		t.Error("a lesson whose approval is missing settled")
	}
}
