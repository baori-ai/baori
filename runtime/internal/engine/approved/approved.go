// Package approved composes what an answered approval gives: the output an approval step hands on, the bound write's
// input with the agreed change, the words of its deadline and the value of its expiry.
package approved

import (
	"maps"
	"time"

	"github.com/baori-ai/baori/runtime/internal/bind"
	"github.com/baori-ai/baori/runtime/internal/engine/listening"
	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// deadlineShape is how a deadline reads in an approval's channel message.
const deadlineShape = "2 January 2006 15:04 UTC"

// Output is what an approved step gives the steps after it: the shown values with the agreed change, who approved,
// and the last comment given.
func Output(approval *store.Approval) map[string]any {
	names := make([]any, 0, len(approval.Answers))
	comment := ""
	for _, answer := range approval.Answers {
		names = append(names, answer.By)
		if answer.Comment != "" {
			comment = answer.Comment
		}
	}
	output := bind.Apply(approval.Shows, approval.Agreed)
	maps.Copy(output, map[string]any{"approved": true, "by": names, "comment": comment})
	return output
}

// Rebound is the bound write's input with the agreed change, digested again, under the same operation.
func Rebound(binding *store.Binding, change map[string]any, answered *store.Approval) (*store.Binding, error) {
	final := bind.Apply(binding.Input, change)
	digest, err := bind.Digest(final)
	if err != nil {
		return nil, err
	}
	return &store.Binding{
		Path: binding.Path, OperationID: binding.OperationID, Digest: digest, Input: final,
		Unordered: stepplan.Unordered(answered),
	}, nil
}

// DeadlineWords says the deadline in an approval's channel message, or nothing when it has none.
func DeadlineWords(approval store.Approval) string {
	if approval.ExpiresAt.IsZero() {
		return ""
	}
	return " (answer by " + approval.ExpiresAt.UTC().Format(deadlineShape) + ")"
}

// Text is the title of an approval step, or the sentence that one at its path is waiting.
func Text(step *plan.Step, path string) string {
	if step.Title != "" {
		return step.Title
	}
	return "An approval is waiting: " + path
}

// Reason is why an approval step stopped when nobody finished it in time.
func Reason(step *plan.Step) string {
	if step.Otherwise != nil && step.Otherwise.Reason != "" {
		return step.Otherwise.Reason
	}
	return "no answer within " + step.Within.Text
}

// Expired is the value of approval.expired: the approval, its step, its deadline, why it stopped, who answered and
// who it still waited for.
func Expired(approval store.Approval, step *events.StepRef, reason string) map[string]any {
	answered := make([]any, 0, len(approval.Answers))
	for _, answer := range approval.Answers {
		answered = append(answered, answer.By)
	}
	return map[string]any{
		"approvalId": approval.ID, "step": step, "expiresAt": approval.ExpiresAt.UnixMilli(),
		"reason": reason, "answeredBy": answered, "waitingFor": listening.WaitingFor(approval),
	}
}

// Due is when a duration of an approval comes due from now, set once at creation, or zero when the plan gives none.
func Due(now time.Time, d plan.Duration) time.Time {
	if d.IsZero() {
		return time.Time{}
	}
	return now.Add(d.Value).UTC()
}
