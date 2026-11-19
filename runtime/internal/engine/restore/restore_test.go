package restore_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/restore"
	"github.com/baori-ai/baori/runtime/internal/engine/scope"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const (
	spare = "spare"
	deep  = "deep"
)

func TestTheKeysOfAFailedGroupsChildrenComeBackFromTheirSavedResults(t *testing.T) {
	saved := map[string]store.StepResult{
		"g":            {Status: events.StatusFailed},
		"g.read":       {Status: events.StatusDone, Output: "found"},
		"g.skip":       {Status: events.StatusSkipped, Output: "nothing"},
		"g.optional":   {Status: events.StatusFailed},
		"g.carried":    {Status: store.StepRefused},
		"g.fell":       {Status: events.StatusFailed},
		"g.fell.spare": {Status: events.StatusDone, Output: spare},
		"g.inner":      {Status: events.StatusDone},
		"g.inner.deep": {Status: events.StatusDone, Output: deep},
		"g.stopped":    {Status: events.StatusFailed},
	}
	steps := []plan.Step{
		{ID: "read"},
		{ID: "skip"},
		{ID: "never"},
		{ID: "optional", Optional: true},
		{ID: "carried", Otherwise: &plan.FailureAction{Action: plan.ActionContinue}},
		{ID: "fell", OrUse: &plan.Step{ID: spare}},
		{ID: "inner", Kind: plan.KindSequence, Steps: []plan.Step{{ID: deep}}},
		{ID: "stopped"},
	}
	sc := scope.New(map[string]any{}, nil)
	restore.Steps(sc, func(path string) (store.StepResult, bool) {
		res, ok := saved[path]
		return res, ok
	}, "g", steps)
	want := map[string]any{
		"read": "found", "skip": "nothing", "optional": nil, "carried": nil, "fell": spare, deep: deep,
	}
	for key, value := range want {
		if got, found := sc.Lookup(key); !found || got != value {
			t.Errorf("%s: got %v (%v), want %v", key, got, found, value)
		}
	}
	for _, key := range []string{"never", "stopped"} {
		if got, found := sc.Lookup(key); found {
			t.Errorf("%s came back as %v", key, got)
		}
	}
}
