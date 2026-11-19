// Package restore puts back into a context the keys the children of a failed group left, from their saved results.
// It runs nothing and asks the worker nothing: each result was saved per child when that child finished.
package restore

import (
	"github.com/baori-ai/baori/runtime/internal/engine/scope"
	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// Result gives the saved result of the step at a path, and whether it ran.
type Result func(path string) (store.StepResult, bool)

// Steps puts back the keys the steps under a prefix left, at any depth.
func Steps(sc *scope.Scope, result Result, prefix string, steps []plan.Step) {
	for i := range steps {
		s := &steps[i]
		step(sc, result, s, place{path: plan.Join(prefix, s.ID), key: s.ID})
	}
}

// place is where a saved result goes: the step's path, and the key its answer sits under.
type place struct {
	path string
	key  string
}

// step gives a saved result, or a fallback's answer, under the key of the step it answers for. A failure the plan
// carried past leaves the key null, as it did when it happened.
func step(sc *scope.Scope, result Result, s *plan.Step, at place) {
	res, ran := result(at.path)
	if !ran {
		return
	}
	if stepplan.IsContainer(s.Kind) {
		Steps(sc, result, at.path, s.Steps)
	} else if res.Status == events.StatusDone || res.Status == events.StatusSkipped {
		sc.Set(at.key, res.Output, res.Untrusted)
	}
	if !failed(res.Status) {
		return
	}
	if s.Optional || (s.Otherwise != nil && s.Otherwise.Action == plan.ActionContinue) {
		sc.Set(at.key, nil, false)
	}
	if s.OrUse != nil {
		step(sc, result, s.OrUse, place{path: plan.Join(at.path, s.OrUse.ID), key: at.key})
	}
}

func failed(status string) bool {
	return status == events.StatusFailed || status == store.StepRefused
}
