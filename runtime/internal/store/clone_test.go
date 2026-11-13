package store_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store"
)

func nested() map[string]any {
	return map[string]any{"order": map[string]any{"lines": []any{map[string]any{"amount": 40.0}}}, "id": "A-1"}
}

// changed changes the nested amount of a value made by nested, through whatever copy holds it.
func changed(value any) {
	order, _ := value.(map[string]any)["order"].(map[string]any)
	lines, _ := order["lines"].([]any)
	lines[0].(map[string]any)["amount"] = 99.0
}

func TestACloneSharesNoMapOrListWithItsSource(t *testing.T) {
	source := nested()
	copied := store.CloneValue(source)
	changed(copied)
	if !reflect.DeepEqual(source, nested()) {
		t.Fatalf("changing the copy changed the source: %v", source)
	}
	if store.CloneMap(nil) != nil || store.CloneValue("plain") != "plain" {
		t.Fatal("a nil map or a plain value did not copy as itself")
	}
}

func TestEveryRecordCloneIsDeep(t *testing.T) {
	approval := store.Approval{
		ID: "ap_1", Approvers: []string{"a"}, CanChange: []string{"amount"}, Shows: nested(), Proposed: nested(),
		Agreed: nested(), Reopened: []string{"x"}, FailedSteps: []store.FailedStep{{}},
		Answers: []store.Answer{{By: "ann", Change: nested()}},
	}
	run := store.CloneRun(store.Run{ID: "r1", Input: nested(), Result: nested(), Plan: json.RawMessage(`{}`)})
	step := store.CloneStep(store.StepResult{
		Input: nested(), Output: nested(), Binding: &store.Binding{Input: nested()}, Answered: &approval,
	})
	event := store.CloneEvent(store.Event{Input: nested(), Output: nested(), Result: nested(), Value: nested()})
	copied := store.CloneApproval(approval)
	for _, value := range []any{
		run.Input, run.Result, step.Input, step.Output, step.Binding.Input, step.Answered.Shows, event.Input,
		event.Output, event.Result, event.Value, copied.Shows, copied.Proposed, copied.Agreed, copied.Answers[0].Change,
	} {
		changed(value)
	}
	copied.Approvers[0] = "changed"
	if !reflect.DeepEqual(approval.Shows, nested()) || !reflect.DeepEqual(approval.Answers[0].Change, nested()) ||
		approval.Approvers[0] != "a" {
		t.Fatalf("a clone shared a value with its source: %+v", approval)
	}
	if bare := store.CloneStep(store.StepResult{}); bare.Binding != nil || bare.Answered != nil {
		t.Fatalf("a bare step gained a binding or an answer: %+v", bare)
	}
}

func TestEraseKeepsWhatRanAndRemovesWhatItCarried(t *testing.T) {
	run := store.Run{ID: "r1", Input: nested(), Result: nested()}
	step := store.StepResult{Status: "done", Input: nested(), Output: nested(), Error: "e", Binding: &store.Binding{}}
	event := store.Event{Type: "STEP_FINISHED", Input: nested(), Value: nested(), Error: "e", Content: "c"}
	store.EraseRun(&run)
	store.EraseStep(&step)
	store.EraseEvent(&event)
	kept := run.ID == "r1" && step.Status == "done" && event.Type == "STEP_FINISHED"
	gone := reflect.DeepEqual([]any{run.Input, run.Result, step.Input, step.Error, event.Value, event.Content},
		[]any{nil, nil, nil, "", map[string]any(nil), ""})
	if !kept || !gone || step.Binding != nil {
		t.Fatalf("erase left %+v %+v %+v", run, step, event)
	}
}
