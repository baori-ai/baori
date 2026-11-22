package inbox

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/store"
)

type brokenPeople struct{}

func (brokenPeople) Person(string) (approvers.Identity, bool, error) {
	return approvers.Identity{}, false, errors.New("the approvers file cannot be read")
}

func TestOtherApprovalsGoStraightThrough(t *testing.T) {
	w := newWorld(t, lessonOfPath(lessonID, learning.PathData))
	other := store.Approval{
		ID: "ap-other", RunID: momoRun, Approvers: []string{roleFinance}, Count: 1, Status: store.ApprovalPending,
	}
	if err := w.store.CreateApproval(other); err != nil {
		t.Fatal(err)
	}
	typed := store.Answer{
		Slot: roleFinance, By: "fin", Unverified: true, Decision: store.ApprovalApproved, Revision: 1, At: now(),
	}
	if _, err := w.answers.AnswerApproval("ap-other", typed); err != nil {
		t.Errorf("another approval was judged as a lesson: %v", err)
	}
	if _, done, err := w.answers.ExpireApproval("ap-other", now()); done || err != nil {
		t.Errorf("another approval expired: %v %v", done, err)
	}
	if _, err := w.answers.AnswerApproval("missing", typed); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("a missing approval gave %v", err)
	}
}

func TestALessonAnswerStopsWhenWhatItReadsFails(t *testing.T) {
	w := newWorld(t, lessonOfPath(lessonID, learning.PathData))
	w.answers.People = brokenPeople{}
	if _, err := w.answers.AnswerApproval(approvalID, approve(ownerOmar)); err == nil {
		t.Error("an unreadable approvers file let the answer through")
	}
	w.answers.People = approversFile()
	w.answers.TaughtBy = func(context.Context, string, string) ([]string, error) { return nil, errors.New("down") }
	if _, err := w.answers.AnswerApproval(approvalID, approve(ownerOmar)); err == nil {
		t.Error("an unreadable teacher let the answer through")
	}
	orphan := Proposal(lessonOfPath(ticketID, learning.PathData), "ap-orphan", "run-gone", "propose", now())
	if err := w.store.CreateApproval(orphan); err != nil {
		t.Fatal(err)
	}
	if _, err := w.answers.AnswerApproval("ap-orphan", approve(ownerOmar)); err == nil {
		t.Error("an approval whose run is gone was answered as a plain one")
	}
	if applied, settled := w.effects.counts(); applied != 0 || settled != 0 {
		t.Errorf("failed reads wrote %d and settled %d", applied, settled)
	}
}

func TestALessonWithNoPeopleOrSettlerIsJudgedByItsName(t *testing.T) {
	w := newWorld(t, lessonOfPath(lessonID, learning.PathData))
	bare := NewAnswers(Answers{Store: w.store, Lessons: w.lessons})
	if _, err := bare.AnswerApproval(approvalID, approve(ownerOmar)); !errors.Is(err, approvers.ErrNotLessonApprover) {
		t.Errorf("a name with no roles got %v", err)
	}
	bare.Settle = w.effects
	if _, err := bare.AnswerApproval(approvalID, store.Answer{
		Slot: approvers.ApproveLessons, By: approvers.ApproveLessons, Decision: store.ApprovalDeclined,
		Revision: 1, At: now(),
	}); !errors.Is(err, approvers.ErrNotLessonApprover) {
		t.Errorf("a slot name posing as a person got %v", err)
	}
	if _, settled := w.effects.counts(); settled != 0 {
		t.Errorf("a refused answer settled %d", settled)
	}
}

func TestTheTenantComesFromTheCaller(t *testing.T) {
	d := Deps{Tenant: func(*http.Request) string { return tenantAcme }}
	request, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	if got := d.tenant(request); got != tenantAcme {
		t.Errorf("the tenant is %q", got)
	}
	notALesson := store.Approval{Approvers: []string{roleFinance}, Shows: map[string]any{"lesson": lessonID}}
	if got := lessonOf(notALesson); got != "" {
		t.Errorf("another approval names lesson %q", got)
	}
}
