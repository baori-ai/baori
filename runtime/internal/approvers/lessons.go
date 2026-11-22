package approvers

import (
	"errors"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// ApproveLessons is the permission to answer Momo's lessons and the one slot a lesson approval names.
const ApproveLessons = "approve-lessons"

// The roles that hold approve-lessons from the start, so nothing has to be set up.
const (
	RoleOwner    = "owner"
	RoleApprover = "approver"
)

// The refusals of a lesson answer, before the store is asked.
var (
	ErrNotLessonApprover = errors.New("only a person holding approve-lessons, owner or approver answers a lesson")
	ErrKeyAnswer         = errors.New("a lesson is answered by a verified person, never by a key or an agent")
	ErrTaught            = errors.New("the person who taught a lesson may not answer it")
)

// HoldsApproveLessons says whether an identity may answer a lesson: it holds approve-lessons, owner or approver.
func HoldsApproveLessons(id Identity) bool {
	return slices.ContainsFunc(id.Roles, func(role string) bool {
		return role == ApproveLessons || role == RoleOwner || role == RoleApprover
	})
}

// IsLesson says whether an approval is a lesson's: it names the approve-lessons slot.
func IsLesson(approval store.Approval) bool {
	return slices.Contains(approval.Approvers, ApproveLessons)
}

// ForLessons gives an identity the approve-lessons role on a lesson approval when it holds the permission through
// owner or approver, so the slot pick finds the one slot a lesson approval names. Any other approval or identity is
// given back as it came.
func ForLessons(approval store.Approval, who Identity) Identity {
	if !IsLesson(approval) || !HoldsApproveLessons(who) || slices.Contains(who.Roles, ApproveLessons) {
		return who
	}
	widened := Identity{Name: who.Name, Roles: slices.Clone(who.Roles)}
	widened.Roles = append(widened.Roles, ApproveLessons)
	return widened
}

// LessonSlot judges one answer of a lesson approval: a typed name or a key is refused, so are Momo and every agent;
// an identity without the permission is refused, and so is the person who taught the lesson, by identity or by the
// signed-in person; then the slot is picked as for any approval, which refuses the run's starter.
func LessonSlot(
	approval store.Approval, who Identity, answer store.Answer, starter events.Actor, taught []string,
) (string, error) {
	if answer.Unverified {
		return "", ErrKeyAnswer
	}
	if !HoldsApproveLessons(who) {
		return "", ErrNotLessonApprover
	}
	if slices.Contains(taught, who.Name) || answer.Person != "" && slices.Contains(taught, answer.Person) {
		return "", ErrTaught
	}
	return Slot(approval, ForLessons(approval, who), starter, "")
}

// Audit is what the audit trail keeps of each lesson answer: who answered, when and the version of the entry they
// answered.
type Audit struct {
	Person  string    `json:"person"`
	At      time.Time `json:"at"`
	Version int       `json:"version"`
}

// AuditOf reads the audit line of a recorded answer: the signed-in person when there is one, else the identity.
func AuditOf(answer store.Answer) Audit {
	person := answer.Person
	if person == "" {
		person = answer.By
	}
	return Audit{Person: person, At: answer.At, Version: answer.Revision}
}
