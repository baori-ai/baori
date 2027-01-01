package approved

import (
	"maps"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// Request is an approval as its people are asked: the step that asks, the plan's name and version, what they are shown
// and, when it binds a write, that write's step.
type Request struct {
	Approval store.Approval
	Step     *plan.Step
	Ref      *events.StepRef
	Policy   string
	Shows    map[string]any
	Bound    *events.StepRef
}

// Requested is the value of approval.requested.
func Requested(r Request) map[string]any {
	approval := r.Approval
	value := map[string]any{
		"approvalId": approval.ID, "step": r.Ref, "approvers": approval.Approvers, "count": approval.Count,
		"via": r.Step.Via, "policyVersion": r.Policy,
	}
	if approval.Shows != nil || len(r.Shows) > 0 {
		value["shows"] = r.Shows
	}
	if len(approval.CanChange) > 0 {
		value["canChange"] = approval.CanChange
	}
	if !r.Step.Within.IsZero() {
		value["within"] = r.Step.Within.Value.Milliseconds()
		value["expiresAt"] = approval.ExpiresAt.UnixMilli()
	}
	if approval.Binds != "" {
		maps.Copy(value, map[string]any{
			"binds": r.Bound, "operationId": approval.OperationID, "digest": approval.Digest, "proposed": approval.Proposed,
		})
	}
	return value
}
