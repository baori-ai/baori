package stepplan_test

import (
	"context"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

func TestStepplanReadsAGateAndItsGroups(t *testing.T) {
	gate := plan.Step{ID: "g", Kind: plan.KindGate, Condition: &plan.Condition{Reads: []string{"a"}}}
	if got := stepplan.DeclaredReads(&gate); len(got) != 1 || stepplan.DeclaredReads(&plan.Step{}) != nil {
		t.Fatalf("declared reads %v", got)
	}
	group := plan.Step{ID: "p", Kind: plan.KindParallel, Steps: []plan.Step{gate}}
	agent := plan.Step{ID: "x", Kind: plan.KindAgent, Plan: &plan.Plan{Steps: []plan.Step{gate}}}
	if !stepplan.IsContainer(group.Kind) || stepplan.IsContainer(plan.KindTool) {
		t.Error("containers are parallel and sequence")
	}
	if !stepplan.HoldsGate(&group) || !stepplan.HoldsGate(&agent) || stepplan.HoldsGate(&plan.Step{}) {
		t.Error("a group holds the gates under it")
	}
	if !stepplan.HoldsGateOrFallback(&gate) || stepplan.HoldsGateOrFallback(&plan.Step{ID: "t"}) {
		t.Error("a gate holds itself")
	}
}

func TestStepplanTriesAndTimeouts(t *testing.T) {
	plain := plan.Step{Timeout: plan.Duration{Value: time.Second}}
	retried := plan.Step{Retry: &plan.Retry{Tries: 3, Timeout: plan.Duration{Value: time.Minute, Text: "1m"}}}
	if stepplan.Tries(&plain) != 1 || stepplan.Tries(&retried) != 3 {
		t.Error("tries")
	}
	if stepplan.Timeout(&plain) != time.Second || stepplan.Timeout(&retried) != time.Minute {
		t.Error("timeouts")
	}
	ctx, cancel := stepplan.WithTimeout(context.Background(), &plain)
	defer cancel()
	if _, ok := ctx.Deadline(); !ok {
		t.Error("a timeout bounds the try")
	}
	open, stop := stepplan.WithTimeout(context.Background(), &plan.Step{})
	defer stop()
	if _, ok := open.Deadline(); ok {
		t.Error("no timeout bounds nothing")
	}
}

func TestStepplanUnwrapsAndJudges(t *testing.T) {
	s := plan.Step{ID: "s", Unwrap: "v"}
	if got, err := stepplan.Unwrap(&s, map[string]any{"v": 1}); err != nil || got != 1 {
		t.Errorf("unwrap %v %v", got, err)
	}
	if _, err := stepplan.Unwrap(&s, "x"); err == nil {
		t.Error("a missing field is an error")
	}
	if got, _ := stepplan.Unwrap(&plan.Step{}, 2); got != 2 {
		t.Error("no unwrap keeps the output")
	}
	if stepplan.Unordered(nil) != nil {
		t.Error("no answer changed nothing")
	}
	if !stepplan.Final(store.RunCompleted) || stepplan.Final(store.RunWaiting) {
		t.Error("final statuses")
	}
	if got := (stepplan.RandomIDs{}).Hex(4); len(got) != 8 {
		t.Errorf("hex %q", got)
	}
}
