// Package approved composes what an answered approval gives: the output an approval step hands on, the bound write's
// input with the agreed change, the words of its deadline and the value of its expiry.
package approved

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/bind"
	"github.com/baori-ai/baori/runtime/internal/engine/listening"
	"github.com/baori-ai/baori/runtime/internal/engine/planpath"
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

// Unordered gives the reason an approval is asked whatever its condition says: an earlier answer among those given
// changed a field of the same write that has no order, so a condition that read the value before cannot be trusted
// (D-01M7B22RP1XPJSEPN2X3TPRGJT). Empty when no earlier answer did.
func Unordered(earlier []store.StepResult) string {
	for _, answer := range earlier {
		if fields := answer.Binding.Unordered; len(fields) > 0 {
			return fmt.Sprintf("an earlier approval changed %s, which has no order, so this approval is asked "+
				"whatever its condition says", strings.Join(fields, " and "))
		}
	}
	return ""
}

// Binding gives, in path order, the saved approvals with an operation id for a write path. A skip's record has none:
// the id is minted at the send, so a skip disturbs no id of the stream.
func Binding(saved map[string]store.StepResult, path string) []store.StepResult {
	found := []store.StepResult{}
	for _, name := range slices.Sorted(maps.Keys(saved)) {
		res := saved[name]
		if res.Binding != nil && !res.Binding.Skipped && res.Binding.Path == path {
			found = append(found, res)
		}
	}
	return found
}

// Inputs gives the inputs people approved, or a skip cleared, for the write at a path and for each write it falls back
// from, the nearest first.
func Inputs(saved map[string]store.StepResult, path string) []map[string]any {
	found := []map[string]any{}
	for ; path != ""; path = planpath.Parent(path) {
		for _, name := range slices.Sorted(maps.Keys(saved)) {
			if bound := saved[name].Binding; bound != nil && bound.Path == path {
				found = append(found, bound.Input)
			}
		}
	}
	return found
}

// HeldTo holds an input to each approval at the paths given: each must have a finished answer or a recorded skip, and
// the input must be what that holds. The paths come from the plan, so an approval that failed or never ran counts.
func HeldTo(paths []string, result func(string) (store.StepResult, bool), input any,
	check func(map[string]any, any) error,
) error {
	for _, path := range paths {
		approval, _ := result(path)
		if approval.Binding == nil || (approval.Status != events.StatusDone && !approval.Binding.Skipped) {
			return fmt.Errorf("the approval at %s has not finished with an answer", path)
		}
		if err := check(approval.Binding.Input, input); err != nil {
			return fmt.Errorf("the approval at %s: %w", path, err)
		}
	}
	return nil
}
