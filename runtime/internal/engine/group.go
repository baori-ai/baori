package engine

import (
	"context"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// runParallel runs its children at once. A child's optional failure is settled inside runStep, so any failure that
// comes back is a required one: it cancels the siblings still running and fails the group.
func (r *runner) runParallel(ctx context.Context, a at) flow {
	group, cancel := context.WithCancel(ctx)
	defer cancel()
	f := frame{scope: a.frame.scope, prefix: a.path, parent: a.span}
	steps := a.step.Steps
	outcomes := make([]flow, len(steps))
	var first flow
	var once sync.Once
	var children sync.WaitGroup
	for i := range steps {
		children.Go(func() {
			s := &steps[i]
			outcomes[i] = r.runStep(group, at{step: s, path: plan.Join(a.path, s.ID), key: s.ID, frame: f})
			if outcomes[i].kind == flowFail || outcomes[i].kind == flowStop {
				once.Do(func() { first = outcomes[i] })
				cancel()
			}
		})
	}
	children.Wait()
	return merged(outcomes, first)
}

// merged picks what a group's children mean together: an unknown write parks the run whatever its siblings did, a
// failure comes next, and a sibling waiting for a person only matters when nothing ended the group. A failure keeps its
// own sentence, and it fails the whole run when any gate among the children could not be evaluated, even a later one.
func merged(outcomes []flow, first flow) flow {
	waiting := flow{}
	unread := false
	for _, outcome := range outcomes {
		unread = unread || outcome.gateUnread
		if outcome.kind != flowPause {
			continue
		}
		if outcome.status == events.StatusParked {
			return outcome
		}
		waiting = outcome
	}
	if first.kind == flowFail {
		first.gateUnread = unread
	}
	if first.kind != flowNext {
		return first
	}
	return waiting
}

// restoreSteps puts back the keys the children of a failed group left, at any depth. It runs nothing and asks the
// worker nothing: each result was saved per child when that child finished.
func (r *runner) restoreSteps(sc *scope, prefix string, steps []plan.Step) {
	for i := range steps {
		s := &steps[i]
		r.restoreStep(sc, s, plan.Join(prefix, s.ID), s.ID)
	}
}

// restoreStep gives a saved result, or a fallback's answer, under the key of the step it answers for. A failure the
// plan carried past leaves the key null, as it did when it happened.
func (r *runner) restoreStep(sc *scope, s *plan.Step, path, key string) {
	res, ran := r.result(path)
	if !ran {
		return
	}
	if isContainer(s.Kind) {
		r.restoreSteps(sc, path, s.Steps)
	} else if res.Status == events.StatusDone || res.Status == events.StatusSkipped {
		sc.set(key, res.Output, res.Untrusted)
	}
	if !hasFailed(res.Status) {
		return
	}
	if s.Optional || (s.Otherwise != nil && s.Otherwise.Action == plan.ActionContinue) {
		sc.set(key, nil, false)
	}
	if s.OrUse != nil {
		r.restoreStep(sc, s.OrUse, plan.Join(path, s.OrUse.ID), key)
	}
}

func (r *runner) announceAgent(a at) {
	r.custom(a, events.NameAgentStarted, map[string]any{
		"agent": a.step.Agent, "version": a.step.Plan.Version, keyStep: ref(a),
	})
}

// runAgent runs a sub-agent's inline plan in a context of its own, under the agent step's path.
func (r *runner) runAgent(ctx context.Context, a at) flow {
	child := newScope(a.input)
	f := frame{scope: child, prefix: a.path, parent: a.span}
	outcome := r.runSteps(ctx, f, a.step.Plan.Steps)
	if outcome.kind == flowPause {
		return outcome
	}
	if outcome.kind == flowNext {
		output, err := r.output(ctx, outputOf{plan: a.step.Plan, path: a.path, scope: child})
		if err != nil {
			outcome = failureFlow(err)
		}
		outcome.output = output
	}
	r.custom(a, events.NameAgentFinished, map[string]any{
		"agent": a.step.Agent, keyOutcome: agentOutcome(outcome), keyStep: ref(a),
	})
	return outcome
}

func agentOutcome(outcome flow) string {
	if outcome.kind == flowStop {
		return events.OutcomeStopped
	}
	if outcome.kind == flowFail {
		return events.OutcomeFailed
	}
	return events.OutcomeCompleted
}
