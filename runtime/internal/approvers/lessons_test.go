package approvers

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

const ownerName = "omar"

func lessonAt() time.Time { return time.Date(2026, 11, 22, 9, 0, 0, 0, time.UTC) }

func lessonApproval(id string) store.Approval {
	return store.Approval{
		ID: id, RunID: "run-momo", Path: "propose", Approvers: []string{ApproveLessons}, Count: 1,
		CanChange: []string{"text"}, Status: store.ApprovalPending, Proposed: map[string]any{"text": "say hello"},
	}
}

type lessonCase struct {
	name   string
	who    Identity
	answer store.Answer
	want   error
}

func lessonCases() []lessonCase {
	verified := store.Answer{Decision: store.ApprovalApproved, Revision: 1, At: lessonAt()}
	typed := verified
	typed.Unverified = true
	signedIn := verified
	signedIn.Person = "acme#teacher"
	return []lessonCase{
		{"approve-lessons", Identity{Name: "lina", Roles: []string{ApproveLessons}}, verified, nil},
		{"owner", Identity{Name: ownerName, Roles: []string{RoleOwner}}, verified, nil},
		{"approver", Identity{Name: "ada", Roles: []string{financeRole, RoleApprover}}, verified, nil},
		{"another role", Identity{Name: "fin", Roles: []string{financeRole}}, verified, ErrNotLessonApprover},
		{"momo's key", Identity{Name: "momo"}, typed, ErrKeyAnswer},
		{"an agent key", Identity{Name: ownerName, Roles: []string{RoleOwner}}, typed, ErrKeyAnswer},
		{"the teacher by name", Identity{Name: "tess", Roles: []string{RoleOwner}}, verified, ErrTaught},
		{"the teacher signed in", Identity{Name: "tom", Roles: []string{RoleOwner}}, signedIn, ErrTaught},
	}
}

// @obligation AC-44
// TestOnlyLessonApproversMayAnswer proves only approve-lessons, owner and approver answer a lesson, never another
// role, Momo's key, an agent key or the person who taught it, and that each accepted answer keeps person, time and
// version.
func TestOnlyLessonApproversMayAnswer(t *testing.T) {
	for _, c := range lessonCases() {
		t.Run(c.name, func(t *testing.T) { checkLessonCase(t, c) })
	}
}

func checkLessonCase(t *testing.T, c lessonCase) {
	t.Helper()
	s := memory.New()
	if err := s.CreateApproval(lessonApproval("ap-1")); err != nil {
		t.Fatal(err)
	}
	slot, err := LessonSlot(lessonApproval("ap-1"), c.who, c.answer, events.Actor{Kind: "schedule"},
		[]string{"tess", "acme#teacher"})
	if !errors.Is(err, c.want) {
		t.Fatalf("got %v, want %v", err, c.want)
	}
	if c.want != nil {
		return
	}
	given := c.answer
	given.Slot, given.By = slot, c.who.Name
	answered, err := s.AnswerApproval("ap-1", given)
	if err != nil || answered.Status != store.ApprovalApproved {
		t.Fatalf("the accepted answer gave %+v and %v", answered, err)
	}
	audit := AuditOf(answered.Answers[0])
	if audit != (Audit{Person: c.who.Name, At: lessonAt(), Version: 1}) {
		t.Errorf("the audit line is %+v", audit)
	}
}

func TestTheStarterOfMomosRunMayNotAnswerItsLesson(t *testing.T) {
	who := Identity{Name: ownerName, Roles: []string{RoleOwner}}
	_, err := LessonSlot(lessonApproval("ap"), who, store.Answer{}, events.Actor{Kind: "person", Name: ownerName}, nil)
	if !errors.Is(err, ErrStarter) {
		t.Fatalf("got %v, want the starter refused", err)
	}
}

func TestForLessonsWidensOnlyLessonApprovalsAndHolders(t *testing.T) {
	owner := Identity{Name: ownerName, Roles: []string{RoleOwner}}
	if got := ForLessons(lessonApproval("ap"), owner); !slices.Contains(got.Roles, ApproveLessons) ||
		len(owner.Roles) != 1 {
		t.Errorf("an owner on a lesson approval got %v and the given roles became %v", got.Roles, owner.Roles)
	}
	other := store.Approval{Approvers: []string{financeRole}}
	if got := ForLessons(other, owner); len(got.Roles) != 1 {
		t.Errorf("an owner on another approval got %v", got.Roles)
	}
	plain := Identity{Name: "fin", Roles: []string{financeRole}}
	if got := ForLessons(lessonApproval("ap"), plain); len(got.Roles) != 1 {
		t.Errorf("a person without the permission got %v", got.Roles)
	}
	held := Identity{Name: "lina", Roles: []string{ApproveLessons}}
	if got := ForLessons(lessonApproval("ap"), held); len(got.Roles) != 1 {
		t.Errorf("a holder of approve-lessons got %v", got.Roles)
	}
}

func TestAuditOfFallsBackToTheIdentity(t *testing.T) {
	if got := AuditOf(store.Answer{By: ownerName, Person: "acme#omar", Revision: 2}); got.Person != "acme#omar" {
		t.Errorf("a signed-in answer is kept as %q", got.Person)
	}
	if got := AuditOf(store.Answer{By: ownerName, Revision: 2}); got.Person != ownerName || got.Version != 2 {
		t.Errorf("a channel answer is kept as %+v", got)
	}
}
