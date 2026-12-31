package handover_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/handover"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const late = "nobody answered"

func TestAC155OnlyAStepThatFailedOnItsOwnTellsTheTeamOnce(t *testing.T) {
	hands := &plan.Step{Otherwise: &plan.FailureAction{Action: plan.ActionHandOver, To: "finance"}}
	of := handover.Ended{Run: "r1", Agent: "refund", Title: "payout"}
	text, told := handover.Failed(hands, store.StepResult{Error: "iban NL00"}, of)
	if !told || text != "Run r1 of refund is handed to finance: the step payout failed." {
		t.Errorf("got %q %v, want finance told with no word of the error", text, told)
	}
	silent := map[string]struct {
		step *plan.Step
		res  store.StepResult
	}{
		"no line":           {&plan.Step{}, store.StepResult{}},
		"another action":    {&plan.Step{Otherwise: &plan.FailureAction{Action: plan.ActionAlert}}, store.StepResult{}},
		"told already":      {hands, store.StepResult{HandedOver: true}},
		"cut off by a stop": {hands, store.StepResult{CutOff: true}},
	}
	for name, c := range silent {
		if text, told := handover.Failed(c.step, c.res, of); told {
			t.Errorf("%s: the team was told %q", name, text)
		}
	}
}

func TestAC155TheReasonIsSaidOnlyForWhatItIsAbout(t *testing.T) {
	line := &plan.FailureAction{Reason: late}
	cases := map[string]struct {
		step *plan.Step
		res  store.StepResult
		want string
	}{
		"no step":              {nil, store.StepResult{}, ""},
		"no line":              {&plan.Step{}, store.StepResult{}, ""},
		"a gate that is false": {&plan.Step{Kind: plan.KindGate, Otherwise: line}, store.StepResult{}, late},
		"a step that failed": {
			&plan.Step{Kind: plan.KindTool, Otherwise: line}, store.StepResult{Status: events.StatusFailed}, late,
		},
		"an approval nobody answered": {
			&plan.Step{Kind: plan.KindApproval, Otherwise: line}, store.StepResult{Error: late}, late,
		},
		"an approval declined": {
			&plan.Step{Kind: plan.KindApproval, Otherwise: line}, store.StepResult{Error: "declined"}, "",
		},
	}
	for name, c := range cases {
		if got := handover.Reason(c.step, c.res); got != c.want {
			t.Errorf("%s: the reason is %q, want %q", name, got, c.want)
		}
	}
}
