package approved_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/approved"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const (
	requestID = "apr_9"
	requestOp = "op_9"
	askedPath = "large.ask"
	amountKey = "amount"
)

func TestARequestSaysWhatItsPeopleAreAsked(t *testing.T) {
	ref := &events.StepRef{ID: "ask"}
	value := approved.Requested(approved.Request{
		Approval: store.Approval{ID: requestID, Approvers: []string{"lead"}, Count: 1},
		Step:     &plan.Step{}, Ref: ref, Policy: "desk@1.0.0",
	})
	want := map[string]any{
		"approvalId": requestID, "step": ref, "approvers": []string{"lead"}, "count": 1, "via": (&plan.Step{}).Via,
		"policyVersion": "desk@1.0.0",
	}
	if !reflect.DeepEqual(value, want) {
		t.Errorf("got %v, want %v", value, want)
	}
}

func TestARequestThatBindsAWriteSaysWhichAndUntilWhen(t *testing.T) {
	bound := &events.StepRef{ID: "refund"}
	value := approved.Requested(approved.Request{
		Approval: store.Approval{
			Binds: "refund", OperationID: requestOp, Digest: "d", Proposed: map[string]any{amountKey: 5.0},
			CanChange: []string{amountKey}, ExpiresAt: time.UnixMilli(60_000),
		},
		Step:  &plan.Step{Within: plan.Duration{Text: "1m", Value: time.Minute}},
		Shows: map[string]any{amountKey: 5.0}, Bound: bound,
	})
	for key, want := range map[string]any{
		"binds": bound, "operationId": requestOp, "digest": "d", "proposed": map[string]any{amountKey: 5.0},
		"canChange": []string{amountKey}, "within": int64(60_000), "expiresAt": int64(60_000),
		"shows": map[string]any{amountKey: 5.0},
	} {
		if !reflect.DeepEqual(value[key], want) {
			t.Errorf("%s is %v, want %v", key, value[key], want)
		}
	}
}

func TestAWriteIsToldHowAnApprovalLeavesItUnanswered(t *testing.T) {
	skipped := store.StepResult{Status: events.StatusSkipped, Binding: &store.Binding{Skipped: true}}
	for name, tc := range map[string]struct {
		saved           map[string]store.StepResult
		earlier, beside bool
		want            string
	}{
		"skipped before it": {map[string]store.StepResult{askedPath: skipped}, true, false, approved.WasSkipped},
		"skipped after it":  {map[string]store.StepResult{askedPath: skipped}, false, false, ""},
		"its group was skipped": {
			map[string]store.StepResult{"large": {Status: events.StatusSkipped}}, true, false, approved.WasSkipped,
		},
		"failed before it": {
			map[string]store.StepResult{askedPath: {Status: events.StatusFailed}},
			true, false,
			"failed, so no person's answer stands",
		},
		"still asked beside it": {map[string]store.StepResult{}, false, true, "has no answer from a person yet"},
		"answered":              {map[string]store.StepResult{askedPath: {Status: events.StatusDone}}, true, true, ""},
	} {
		result := func(path string) (store.StepResult, bool) { res, ran := tc.saved[path]; return res, ran }
		if got := approved.NobodyAnswered(result, askedPath, tc.earlier, tc.beside); got != tc.want {
			t.Errorf("%s: got %q, want %q", name, got, tc.want)
		}
	}
}
