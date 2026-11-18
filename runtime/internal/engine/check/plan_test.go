package check_test

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/check"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

func knownBut(kind string) func(string) bool {
	return func(seen string) bool { return seen != kind }
}

// AC-11: the plan check, run only after an Emergency stop refusal, names the first step the guard cannot run.
func TestAC11ThePlanCheckNamesTheFirstStepTheGuardCannotRun(t *testing.T) {
	manual := write("manual")
	bound := &plan.Plan{Steps: []plan.Step{
		approvalOf("refund"),
		{ID: "g", Kind: plan.KindSequence, OrUse: &manual, Steps: []plan.Step{write("refund")}},
	}}
	for _, c := range []struct {
		name  string
		guard check.Guard
		plan  *plan.Plan
		want  string
	}{
		{"an unknown kind", check.Guard{Known: knownBut(plan.KindCode)}, &plan.Plan{Steps: []plan.Step{
			{ID: "first", Kind: plan.KindCode}, {ID: "second", Kind: plan.KindAI},
		}}, "step first is a code step, which is not supported"},
		{"a live ai step with no models", check.Guard{Known: knownBut(""), Live: &check.Live{}}, &plan.Plan{
			Steps: []plan.Step{{ID: "think", Kind: plan.KindAI}},
		}, "in live mode"},
		{"too few approvers", check.Guard{Known: knownBut("")}, &plan.Plan{Steps: []plan.Step{
			{ID: "ask", Kind: plan.KindApproval, Count: 2, Approvers: []string{"ops"}},
		}}, "asks for 2 approvals from 1 approvers"},
		{"a fallback for a bound write", check.Guard{Known: knownBut("")}, bound, "which an approval binds"},
		{"a plan it can run", check.Guard{Known: knownBut(""), Live: &check.Live{Models: true}}, &plan.Plan{
			Steps: []plan.Step{{ID: "think", Kind: plan.KindAI}},
		}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			err := c.guard.Plan(c.plan)
			if (c.want == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), c.want)) {
				t.Errorf("got %v, want %q", err, c.want)
			}
		})
	}
}
