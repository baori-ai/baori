package engine

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/baori-ai/baori/runtime/internal/engine/loop"
	"github.com/baori-ai/baori/runtime/internal/engine/research"
	"github.com/baori-ai/baori/runtime/internal/engine/scope"
	"github.com/baori-ai/baori/runtime/internal/engine/slice"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// The names a research step's own steps read beside the context before it (B16).
const (
	nameQuestion = "question"
	nameRound    = "round"
	namePrevious = "previous"
	nameAnswers  = "answers"
	nameGaps     = "gaps"
)

// errResearchShape is a research step without its three steps, which a checked plan never has.
var errResearchShape = errors.New("a research step needs its split, branch and join steps")

// runResearch runs a research step (B16): rounds of its split, its branch once per small question in lanes under its
// deadline, and its join, until the join answers or a cap or the budget ends it. A failed or late branch is a named
// gap given to the join; a failed split or join fails the step. Each round records research.round.
func (r *runner) runResearch(ctx context.Context, a at) flow {
	if len(a.step.Steps) != 3 {
		return flow{kind: flowFail, message: "step " + a.path + ": " + errResearchShape.Error()}
	}
	split, branch, join := a.step.Steps[0], a.step.Steps[1], a.step.Steps[2]
	untrusted := a.frame.scope.ReadsUntrusted(a.step.Reads)
	var question any
	if len(a.step.Reads) > 0 {
		question, _ = a.frame.scope.Lookup(a.step.Reads[0])
	}
	one := func(ctx context.Context, prefix string, own *scope.Scope, s plan.Step) (any, error) {
		outcome := r.runSteps(ctx, frame{scope: own, prefix: prefix, parent: a.span, fence: a.frame.fence}, []plan.Step{s})
		if outcome.kind != flowNext {
			return nil, &stepEnded{outcome: outcome}
		}
		value, _ := own.Lookup(s.ID)
		return value, nil
	}
	asked := func(round int) *scope.Scope {
		own := a.frame.scope.Child()
		own.Set(nameQuestion, question, untrusted)
		own.Set(nameRound, round, false)
		return own
	}
	roundPath := func(round int) string { return a.path + "/r" + strconv.Itoa(round) }
	drive := research.Research{
		Rounds: a.step.Rounds, Branches: a.step.Branches, Within: a.step.BranchWithin.Value,
		Lanes: r.slices().LanesAllowed(slice.LoopRef{Path: a.path}, slice.LaneSignals{ItemsLeft: -1}),
		Split: func(ctx context.Context, round int, previous any) ([]string, error) {
			own := asked(round)
			own.Set(namePrevious, previous, true)
			value, err := one(ctx, roundPath(round), own, split)
			if err != nil {
				return nil, err
			}
			return questionsOf(value), nil
		},
		Branch: func(ctx context.Context, round int, key, small string) (any, error) {
			own := a.frame.scope.Child()
			own.Set(loop.NameItem, small, true)
			return one(ctx, roundPath(round)+"/"+loop.Segment(key), own, branch)
		},
		Join: func(ctx context.Context, round int, answers []research.Answer, gaps []research.Gap) (research.Joined, error) {
			own := asked(round)
			own.Set(nameAnswers, plain(answers), true)
			own.Set(nameGaps, plain(gaps), true)
			value, err := one(ctx, roundPath(round), own, join)
			if err != nil {
				return research.Joined{}, err
			}
			return joinedOf(value), nil
		},
		Spent: func() bool { return r.budgetStopped() != "" },
		Told: func(round research.Round) {
			r.custom(a, events.NameResearchRound, map[string]any{
				keyStep: ref(a), "round": round.Number, "branches": round.Branches, "answered": round.Answered,
				"gaps": plain(round.Gaps), "outcome": round.Outcome,
			})
		},
	}
	out, err := research.Run(ctx, drive)
	if err != nil {
		var own *stepEnded
		if errors.As(err, &own) {
			return own.outcome
		}
		return flow{kind: flowFail, message: "step " + a.path + ": " + err.Error()}
	}
	return flow{output: plain(out)}
}

// stepEnded carries a split, branch or join that did not go on: a branch's becomes a gap with its sentence, a split's
// or join's ends the research step as that step ended.
type stepEnded struct{ outcome flow }

func (e *stepEnded) Error() string {
	if e.outcome.message != "" {
		return e.outcome.message
	}
	return "the step did not finish"
}

// plain gives a value as the context keeps JSON: maps, lists, strings and numbers.
func plain(value any) any {
	var out any
	encoded, _ := json.Marshal(value)
	_ = json.Unmarshal(encoded, &out)
	return out
}

// questionsOf reads the split's small questions: its questions field, or the list it gave.
func questionsOf(value any) []string {
	if fields, ok := value.(map[string]any); ok {
		value = fields["questions"]
	}
	list, _ := value.([]any)
	out := make([]string, 0, len(list))
	for _, q := range list {
		if text, ok := q.(string); ok {
			out = append(out, text)
		}
	}
	return out
}

// joinedOf reads the join's output: again true asks another round; its answer field, else the whole output, is the
// answer.
func joinedOf(value any) research.Joined {
	fields, ok := value.(map[string]any)
	if !ok {
		return research.Joined{Answer: value}
	}
	again, _ := fields["again"].(bool)
	if answer, has := fields["answer"]; has {
		return research.Joined{Again: again, Answer: answer}
	}
	if again {
		return research.Joined{Again: true}
	}
	return research.Joined{Answer: value}
}
