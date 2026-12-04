package stepplan_test

import (
	"math"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

const (
	pay       = "pay"
	payPath   = "refund.pay"
	payAmount = "amount"
)

func TestAToolCallLeavesItsStartArgumentsEndAndResult(t *testing.T) {
	call := stepplan.ToolCallID(payPath, 2)
	step := &plan.Step{ID: pay, Tool: pay, Service: "payments", Access: plan.AccessWrite}
	got := stepplan.ToolCallEvents(call, &events.StepRef{ID: pay}, step, map[string]any{payAmount: 40})
	if call != "refund.pay#2" || len(got) != 3 || got[0].ToolCallName != pay || got[0].Service != "payments" {
		t.Fatalf("call %s, events %+v", call, got)
	}
	if got[1].Delta != `{"amount":40}` || got[2].Type != events.TypeToolCallEnd {
		t.Fatalf("events %+v", got)
	}
}

func TestAToolResultThatJSONCannotHoldIsNullAndADoneResultKeepsItsTrust(t *testing.T) {
	call := stepplan.ToolCallID(payPath, 1)
	result := stepplan.ToolResultEvent(call, "msg_1", math.Inf(1))
	if result.Content != "null" || result.MessageID != "msg_1" || result.Role != "tool" {
		t.Fatalf("result %+v", result)
	}
	done := stepplan.DoneWith("out", wire.ExecuteResponse{Untrusted: true})
	if done.Status != events.StatusDone || done.Output != "out" || !done.Untrusted {
		t.Fatalf("done %+v", done)
	}
}

func TestAGateWithNoLineOfItsOwnStops(t *testing.T) {
	if got := stepplan.OtherwiseOrStop(&plan.Step{}); got.Action != "stop" {
		t.Fatalf("got %+v", got)
	}
	own := &plan.FailureAction{Action: plan.ActionContinue}
	if got := stepplan.OtherwiseOrStop(&plan.Step{Otherwise: own}); got != own {
		t.Fatalf("got %+v", got)
	}
}

func TestAC1102AWriteThatMayHaveLeftIsRecordedUnknown(t *testing.T) {
	if stepplan.OpStatus(true) != store.OpUnknown || stepplan.OpStatus(false) != store.OpPending {
		t.Error("an operation that may have left was not recorded unknown, or a fresh one not pending")
	}
}
