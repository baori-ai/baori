package restore_test

import (
	"reflect"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/restore"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const (
	broke   = "it broke"
	inGroup = "g.one"
	fell    = "fell"
	one     = "one"
	off     = "off"
	lost    = "lost"
)

func resultsOf(saved map[string]store.StepResult) restore.Result {
	return func(path string) (store.StepResult, bool) {
		res, ok := saved[path]
		return res, ok
	}
}

func TestTheFailedStepsAreListedAtAnyDepthInPlanOrder(t *testing.T) {
	failed := store.StepResult{Status: events.StatusFailed, Error: broke}
	saved := map[string]store.StepResult{
		off: {Status: events.StatusSkipped}, "off.in": failed, "g": failed, inGroup: failed,
		fell: failed, "fell.spare": {Status: events.StatusDone}, lost: failed, "lost.spare": failed,
		"sub": {Status: events.StatusDone}, "sub.deep": failed,
	}
	steps := []plan.Step{
		{ID: off, Steps: []plan.Step{{ID: "in"}}},
		{ID: "g", Steps: []plan.Step{{ID: one}, {ID: "two"}}},
		{ID: fell, OrUse: &plan.Step{ID: spare}},
		{ID: lost, OrUse: &plan.Step{ID: spare}},
		{ID: "sub", Plan: &plan.Plan{Steps: []plan.Step{{ID: deep}}}},
		{ID: "later"},
	}
	want := []store.FailedStep{
		{Path: "g", Error: broke},
		{Path: inGroup, Error: broke},
		{Path: "g.two", Error: "it did not run"},
		{Path: lost, Error: broke},
		{Path: "lost.spare", Error: broke},
		{Path: "sub.deep", Error: broke},
	}
	if got := restore.Failed(resultsOf(saved), steps); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestAGateNobodyReachedIsFoundUnlessItsStepWasSkippedOrItsFallbackHadNoReason(t *testing.T) {
	gate := plan.Step{ID: "gate", Kind: plan.KindGate}
	cases := map[string]struct {
		steps []plan.Step
		saved map[string]store.StepResult
		want  bool
	}{
		"never ran": {steps: []plan.Step{gate}, want: true},
		"ran":       {steps: []plan.Step{gate}, saved: map[string]store.StepResult{"g.gate": {Status: events.StatusDone}}},
		"under a skipped one": {
			steps: []plan.Step{{ID: off, Steps: []plan.Step{gate}}},
			saved: map[string]store.StepResult{"g.off": {Status: events.StatusSkipped}},
		},
		"in an idle fallback": {steps: []plan.Step{{ID: one, OrUse: &gate}}},
		"in a due fallback": {
			steps: []plan.Step{{ID: one, OrUse: &gate}},
			saved: map[string]store.StepResult{inGroup: {Status: events.StatusFailed}}, want: true,
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			group := &plan.Step{ID: "g", Steps: c.steps}
			if got := restore.GateNeverReached(resultsOf(c.saved), group, "g"); got != c.want {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}
