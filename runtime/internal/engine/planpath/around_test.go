package planpath_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/planpath"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

func TestAroundIsTheNearestSubAgentsPlanOrTheTopPlan(t *testing.T) {
	inner := &plan.Plan{Agent: "inner", Steps: []plan.Step{group("g", plan.KindSequence, write(send))}}
	top := &plan.Plan{Agent: "top", Steps: []plan.Step{{ID: "sub", Kind: plan.KindAgent, Plan: inner}, write(send)}}
	if got := planpath.Around(top, "sub.g.send"); got != inner {
		t.Fatalf("a step inside the sub-agent belongs to %+v", got)
	}
	if got := planpath.Around(top, send); got != top {
		t.Fatalf("a top step belongs to %+v", got)
	}
}

const parallelA = "p.a"

func TestBesideInParallelReadsTheNearestGroupHoldingBoth(t *testing.T) {
	top := &plan.Plan{Steps: []plan.Step{
		group("p", plan.KindParallel, write("a"), write("b")),
		group("s", plan.KindSequence, write("c"), write("d")),
	}}
	for _, c := range []struct {
		one, other string
		want       bool
	}{
		{parallelA, "p.b", true},
		{"s.c", "s.d", false},
		{parallelA, parallelA + ".fallback", false},
		{parallelA, "s.c", false},
	} {
		if got := planpath.BesideInParallel(top, c.one, c.other); got != c.want {
			t.Errorf("%s beside %s: got %v, want %v", c.one, c.other, got, c.want)
		}
	}
}

func TestNamesItsApprovalFindsTheNamedApprovalOfTheWriteOrItsOrigin(t *testing.T) {
	top := &plan.Plan{Steps: []plan.Step{approval("ask", send), write(send), approval("other", "elsewhere")}}
	if !planpath.NamesItsApproval(top, send, "ask") {
		t.Fatal("the approval binding the write was not found")
	}
	if planpath.NamesItsApproval(top, send, "other") {
		t.Fatal("an approval binding another write was taken")
	}
}
