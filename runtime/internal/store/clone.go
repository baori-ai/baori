package store

import (
	"maps"
	"slices"
)

// CloneValue copies a decoded JSON value deeply, so a store never shares a map or a list with its caller.
func CloneValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		return CloneMap(typed)
	case []any:
		copied := make([]any, len(typed))
		for i, item := range typed {
			copied[i] = CloneValue(item)
		}
		return copied
	default:
		return value
	}
}

// CloneMap copies a decoded JSON object deeply.
func CloneMap(value map[string]any) map[string]any {
	if value == nil {
		return nil
	}
	copied := maps.Clone(value)
	for name, item := range value {
		copied[name] = CloneValue(item)
	}
	return copied
}

// CloneRun copies a run deeply.
func CloneRun(run Run) Run {
	copied := run
	copied.Input = CloneValue(run.Input)
	copied.Result = CloneValue(run.Result)
	copied.Plan = slices.Clone(run.Plan)
	return copied
}

// CloneStep copies a step result deeply.
func CloneStep(step StepResult) StepResult {
	copied := step
	copied.Input = CloneValue(step.Input)
	copied.Output = CloneValue(step.Output)
	if step.Binding != nil {
		binding := *step.Binding
		binding.Input = CloneMap(step.Binding.Input)
		copied.Binding = &binding
	}
	if step.Answered != nil {
		answered := CloneApproval(*step.Answered)
		copied.Answered = &answered
	}
	return copied
}

// CloneEvent copies an event deeply.
func CloneEvent(e Event) Event {
	copied := e
	copied.Input = CloneValue(e.Input)
	copied.Output = CloneValue(e.Output)
	copied.Result = CloneValue(e.Result)
	copied.Value = CloneMap(e.Value)
	copied.Reads = slices.Clone(e.Reads)
	return copied
}

// CloneApproval copies an approval deeply.
func CloneApproval(approval Approval) Approval {
	copied := approval
	copied.Approvers = slices.Clone(approval.Approvers)
	copied.CanChange = slices.Clone(approval.CanChange)
	copied.ChangeKinds = maps.Clone(approval.ChangeKinds)
	copied.Shows = CloneMap(approval.Shows)
	copied.Proposed = CloneMap(approval.Proposed)
	copied.Agreed = CloneMap(approval.Agreed)
	copied.Reopened = slices.Clone(approval.Reopened)
	copied.FailedSteps = slices.Clone(approval.FailedSteps)
	copied.Answers = make([]Answer, len(approval.Answers))
	for i, a := range approval.Answers {
		copied.Answers[i] = a
		copied.Answers[i].Change = CloneMap(a.Change)
	}
	return copied
}

// EraseRun removes the content of a run record and keeps what ran and when.
func EraseRun(run *Run) {
	run.Input, run.Result = nil, nil
}

// EraseStep removes what a step took and gave.
func EraseStep(step *StepResult) {
	step.Input, step.Output, step.Error, step.Binding, step.Answered = nil, nil, "", nil, nil
}

// EraseOperation removes the answer an operation kept.
func EraseOperation(op *Operation) {
	op.Answer, op.Facts = nil, nil
}

// EraseEvent removes the content an event carries.
func EraseEvent(e *Event) {
	e.Input, e.Output, e.Result, e.Value = nil, nil, nil, nil
	e.Error, e.Message, e.Content, e.Delta = "", "", "", ""
}
