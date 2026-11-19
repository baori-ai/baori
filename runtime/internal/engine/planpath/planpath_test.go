package planpath_test

import (
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/planpath"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

const send = "send"

func write(id string) plan.Step {
	return plan.Step{ID: id, Kind: plan.KindTool, Access: plan.AccessWrite}
}

func approval(id, binds string) plan.Step {
	return plan.Step{ID: id, Kind: plan.KindApproval, Binds: binds}
}

func group(id, kind string, steps ...plan.Step) plan.Step {
	return plan.Step{ID: id, Kind: kind, Steps: steps}
}

func TestStepAtFindsAStepByItsPathAndParentClimbsOneLevel(t *testing.T) {
	top := &plan.Plan{Steps: []plan.Step{group("outer", plan.KindSequence, write(send))}}
	if s := planpath.StepAt(top, "outer.send"); s == nil || s.ID != send {
		t.Fatalf("StepAt gave %+v", s)
	}
	if planpath.StepAt(top, "outer.missing") != nil {
		t.Fatal("a missing path gave a step")
	}
	if planpath.Parent("outer.send") != "outer" || planpath.Parent("outer") != "" {
		t.Fatal("Parent climbed wrong")
	}
}

func TestLevelsStopAtAnAgentStep(t *testing.T) {
	inner := group("sub", plan.KindAgent, group("g", plan.KindSequence, write(send)))
	top := &plan.Plan{Steps: []plan.Step{group("outer", plan.KindSequence, inner)}}
	if got := planpath.Levels(top, "outer.sub.g.send"); !slices.Equal(got, []string{"outer.sub.g", "outer.sub"}) {
		t.Fatalf("Levels gave %v", got)
	}
	if got := planpath.Levels(top, "top"); !slices.Equal(got, []string{""}) {
		t.Fatalf("Levels of a top step gave %v", got)
	}
}

func TestCandidatesPreferTheExactWriteThenLookDeeperButNotIntoAnAgent(t *testing.T) {
	top := &plan.Plan{Steps: []plan.Step{
		approval("ask", send),
		write(send),
		group("g", plan.KindSequence, write(send)),
	}}
	if got := planpath.Candidates(top, "ask", send); !slices.Equal(got, []string{send}) {
		t.Fatalf("the exact write lost: %v", got)
	}
	deep := &plan.Plan{Steps: []plan.Step{
		approval("ask", send),
		group("a", plan.KindSequence, write(send)),
		group("b", plan.KindSequence, write(send)),
		group("sub", plan.KindAgent, group("c", plan.KindSequence, write(send))),
		{ID: send, Kind: plan.KindAI},
	}}
	if got := planpath.Candidates(deep, "ask", send); !slices.Equal(got, []string{"a.send", "b.send"}) {
		t.Fatalf("the nested writes are %v", got)
	}
	if got := planpath.Approvals(deep, "a.send"); !slices.Equal(got, []string{"ask"}) {
		t.Fatalf("the approvals binding a.send are %v", got)
	}
	if got := planpath.Candidates(deep, "ask", "none"); got != nil {
		t.Fatalf("an unknown id gave %v", got)
	}
}
