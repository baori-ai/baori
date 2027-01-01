package check_test

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/check"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

const (
	sum    = "amount"
	refund = "refund"
)

func TestAFalseStandsOnlyWhenTheGuardReadsTheSameFromTrustedValues(t *testing.T) {
	over := &plan.Check{Read: "input.amount", Op: ">", Value: 100.0}
	amount := func(value any) map[string]any { return map[string]any{"input": map[string]any{sum: value}} }
	for name, one := range map[string]struct {
		judged    *plan.Check
		values    map[string]any
		untrusted bool
		want      string
	}{
		"no check":        {want: "has no check it can read"},
		"the guard's yes": {judged: over, values: amount(140.0), want: "the worker answered false, but input.amount is 140"},
		"nothing to read": {judged: over, values: map[string]any{}, want: "the guard could not tell from input.amount"},
		"outside content": {judged: over, values: amount(20.0), untrusted: true, want: "input.amount holds outside content"},
		"the same no":     {judged: over, values: amount(20.0)},
	} {
		t.Run(name, func(t *testing.T) {
			got := check.FalseReason(one.judged, one.values, func([]string) bool { return one.untrusted })
			if !strings.Contains(got, one.want) || one.want == "" && got != "" {
				t.Errorf("got %q, want %q", got, one.want)
			}
		})
	}
}

func TestAnApprovalInAGroupThatMaySkipItBindsNoWriteOutsideTheGroup(t *testing.T) {
	pay := plan.Step{ID: refund, Kind: plan.KindTool, Access: plan.AccessWrite}
	ask := plan.Step{ID: "large", Kind: plan.KindApproval, Binds: refund}
	group := plan.Step{ID: "risky", Kind: plan.KindSequence, Steps: []plan.Step{ask}}
	if err := check.GroupSkips(&plan.Plan{Steps: []plan.Step{group, pay}}); err != nil {
		t.Errorf("a group with no condition was refused: %v", err)
	}
	group.Condition = &plan.Condition{Label: "when risky"}
	err := check.GroupSkips(&plan.Plan{Steps: []plan.Step{group, pay}})
	if err == nil || !strings.HasSuffix(err.Error(),
		"binds refund outside the risky group, whose condition can skip it; move the approval or the write") {
		t.Errorf("got %v", err)
	}
	group.Steps = append(group.Steps, pay)
	if err := check.GroupSkips(&plan.Plan{Steps: []plan.Step{group}}); err != nil {
		t.Errorf("a write inside the group was refused: %v", err)
	}
}
