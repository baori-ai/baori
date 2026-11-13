package check_test

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/check"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

func write(id string) plan.Step {
	return plan.Step{ID: id, Kind: plan.KindTool, Access: plan.AccessWrite}
}

func approvalOf(binds string) plan.Step {
	return plan.Step{ID: "large", Kind: plan.KindApproval, Binds: binds}
}

func TestTD01M6JRYPCPAFallbackStandingInForABoundWriteIsNamed(t *testing.T) {
	manual := write("manual")
	nested := plan.Step{ID: "inner", Kind: plan.KindTool, OrUse: &plan.Step{
		ID: "refund", Kind: plan.KindTool,
		Access: plan.AccessWrite,
	}}
	cases := []struct {
		name  string
		owner plan.Step
	}{
		{"a group", plan.Step{ID: "g", Kind: plan.KindSequence, OrUse: &manual, Steps: []plan.Step{write("refund")}}},
		{"an agent", plan.Step{
			ID: "sub", Kind: plan.KindAgent, OrUse: &manual,
			Plan: &plan.Plan{Steps: []plan.Step{write("refund")}},
		}},
		{"a fallback inside", plan.Step{ID: "g", Kind: plan.KindSequence, OrUse: &manual, Steps: []plan.Step{nested}}},
		{"a write deeper in the fallback", plan.Step{
			ID: "g", Kind: plan.KindSequence, Steps: []plan.Step{write("refund")},
			OrUse: &plan.Step{ID: "h", Kind: plan.KindSequence, Steps: []plan.Step{{
				ID: "x", Kind: plan.KindCode,
				OrUse: &manual,
			}}},
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := &plan.Plan{Steps: []plan.Step{approvalOf("refund"), tc.owner}}
			if got := check.FallbackOfBoundWrite(p); !strings.Contains(got, "holds refund, which an approval binds") {
				t.Errorf("got %q", got)
			}
		})
	}
}

func TestAFallbackBesideNoBoundWriteIsLeftAlone(t *testing.T) {
	manual := write("manual")
	note := plan.Step{ID: "note", Kind: plan.KindCode}
	for name, owner := range map[string]plan.Step{
		"an unbound write":          {ID: "g", Kind: plan.KindSequence, OrUse: &manual, Steps: []plan.Step{write("other")}},
		"a fallback with no writes": {ID: "g", Kind: plan.KindSequence, OrUse: &note, Steps: []plan.Step{write("refund")}},
		"a plain step":              {ID: "refund", Kind: plan.KindTool, Access: plan.AccessWrite, OrUse: &manual},
	} {
		p := &plan.Plan{Steps: []plan.Step{approvalOf("refund"), owner, approvalOf("")}}
		if got := check.FallbackOfBoundWrite(p); got != "" {
			t.Errorf("%s: got %q", name, got)
		}
	}
}
