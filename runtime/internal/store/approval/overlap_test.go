package approval_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

const messageName = "message"

// parentApproval lets a person change both the whole message and its subject, which overlap.
func parentApproval() store.Approval {
	approval := emailApproval()
	approval.CanChange = append(approval.CanChange, messageName)
	approval.ChangeKinds = nil
	return approval
}

// TestAChangeToAFieldAndAFieldInsideItIsRefused proves a change set naming a parent and its child is refused as not
// changeable before anything is applied, whichever of the two is given first, and never panics.
//
// @obligation AC-5
func TestAChangeToAFieldAndAFieldInsideItIsRefused(t *testing.T) {
	for _, parent := range []any{noteText, map[string]any{eventSubject: "inner"}} {
		err := answerPath(t, parentApproval(), map[string]any{messageName: parent, subjectName: "Q3"})
		if !errors.Is(err, store.ErrNotChangeable) {
			t.Fatalf("got %v, want ErrNotChangeable", err)
		}
		if !strings.Contains(err.Error(), "message and message.subject") {
			t.Errorf("the refusal does not name both fields: %v", err)
		}
	}
}

// TestAChangeOverlappingAnAgreedChangeIsRefused proves the same for a change that overlaps one agreed before, in both
// orders: the subject agreed and then the whole message, and the whole message agreed and then the subject.
//
// @obligation AC-5
func TestAChangeOverlappingAnAgreedChangeIsRefused(t *testing.T) {
	orders := [][2]map[string]any{
		{{subjectName: "Q3"}, {messageName: noteText}},
		{{messageName: noteText}, {subjectName: "Q3"}},
	}
	for _, order := range orders {
		approval := parentApproval()
		approval.Approvers = []string{approver, "second"}
		approval.Count = 2
		m := memory.New()
		if err := m.CreateApproval(approval); err != nil {
			t.Fatalf("create: %v", err)
		}
		first := store.Answer{By: "bo", Slot: approver, Decision: store.ApprovalApproved, Revision: 1, Change: order[0]}
		saved, err := m.AnswerApproval(approval.ID, first)
		if err != nil {
			t.Fatalf("first answer: %v", err)
		}
		second := store.Answer{
			By: "al", Slot: "second", Decision: store.ApprovalApproved, Revision: saved.Revision, Change: order[1],
		}
		if _, err := m.AnswerApproval(approval.ID, second); !errors.Is(err, store.ErrNotChangeable) {
			t.Errorf("after %v, %v: got %v, want ErrNotChangeable", order[0], order[1], err)
		}
	}
}
