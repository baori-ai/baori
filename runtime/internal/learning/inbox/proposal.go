package inbox

import (
	"time"

	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// TextField is the one value an approver may change on a proposal: the lesson's text.
const TextField = "text"

// Deadline is how long a proposal waits for an answer before it closes as not answered.
const Deadline = 7 * 24 * time.Hour

// Card is a lesson's proposal card, the learning.json proposalCard an approval shows: ids, kind, path, text, the
// evidence by roles and counts, the confidence and the replay's counts. It carries no person.
func Card(l learning.Lesson) map[string]any {
	card := map[string]any{
		"lesson": l.ID, "agent": l.Agent, "kind": string(l.Kind), "path": string(l.Path), "text": l.Text,
		"evidence": evidenceOf(l.Evidence), "confidence": l.Confidence,
	}
	if l.Proof != nil {
		card["proof"] = map[string]any{
			"passed": l.Proof.Passed, "exposing": len(l.Proof.Exposing), "kept": len(l.Proof.Kept), "diff": l.Proof.Diff,
		}
	}
	return card
}

func evidenceOf(e learning.Evidence) map[string]any {
	roles := make([]any, 0, len(e.Roles))
	for _, role := range e.Roles {
		roles = append(roles, map[string]any{"role": role.Role, "people": role.People})
	}
	runs := make([]any, 0, len(e.Runs))
	for _, run := range e.Runs {
		runs = append(runs, run)
	}
	data := map[string]any{}
	for name, value := range e.Data {
		data[name] = value
	}
	return map[string]any{"reason": e.Reason, "rationale": e.Rationale, "runs": runs, "roles": roles, "data": data}
}

// Proposal is the approval a lesson is asked as on Momo's run: the approve-lessons slot, one signature, the card
// shown, the text proposed and only the text open to change, closing after Deadline.
func Proposal(l learning.Lesson, id, run, path string, now time.Time) store.Approval {
	return store.Approval{
		ID: id, RunID: run, Path: path, Approvers: []string{approvers.ApproveLessons}, Count: 1,
		CanChange: []string{TextField}, Status: store.ApprovalPending, Shows: Card(l),
		Proposed: map[string]any{TextField: l.Text}, ExpiresAt: now.Add(Deadline),
	}
}

// lessonOf reads the lesson id a lesson approval's card names, or nothing for any other approval.
func lessonOf(approval store.Approval) string {
	if !approvers.IsLesson(approval) {
		return ""
	}
	id, _ := approval.Shows["lesson"].(string)
	return id
}
