package stepplan

import (
	"encoding/json"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// ToolCallID names one attempt of a tool step's call.
func ToolCallID(path string, attempt int) string {
	return fmt.Sprintf("%s#%d", path, attempt)
}

// ToolCallEvents are the events a tool call leaves as it starts: its name, the input as an event may show it, and its
// end.
func ToolCallEvents(call string, step *events.StepRef, s *plan.Step, shown any) []events.Event {
	return []events.Event{
		{
			Type: events.TypeToolCallStart, ToolCallID: call, ToolCallName: s.Tool, Step: step,
			Service: s.Service, Access: s.Access,
		},
		{Type: events.TypeToolCallArgs, ToolCallID: call, Delta: asJSON(shown)},
		{Type: events.TypeToolCallEnd, ToolCallID: call},
	}
}

// ToolResultEvent is the event of a tool call's answer, under the message id given.
func ToolResultEvent(call, messageID string, output any) events.Event {
	return events.Event{
		Type: events.TypeToolCallResult, ToolCallID: call, MessageID: messageID, Role: "tool", Content: asJSON(output),
	}
}

func asJSON(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		return "null"
	}
	return string(data)
}

// DoneWith is the result of a step that answered with an output.
func DoneWith(output any, answer wire.ExecuteResponse) store.StepResult {
	return store.StepResult{Status: events.StatusDone, Output: output, Untrusted: answer.Untrusted, Cost: answer.Cost}
}

// OpStatus is the status an attempt records its write operation with. One that may already have reached the provider
// stays unknown until it is sent again, so a crash before that send never leaves it pending, as if it had never left.
func OpStatus(mayHaveLeft bool) string {
	if mayHaveLeft {
		return store.OpUnknown
	}
	return store.OpPending
}
