package research

import (
	"context"
	"strconv"

	"github.com/baori-ai/baori/runtime/internal/engine/loop"
	"github.com/baori-ai/baori/runtime/internal/engine/scope"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// Steps is a research step's own three steps as its rounds run them, each on a context of its own under the round's
// path: the split, the branch and the join.
type Steps struct {
	step      *plan.Step
	path      string
	scope     *scope.Scope
	run       RunStep
	question  any
	untrusted bool
}

// RunStep runs one of the three under a path prefix on its own context; an error says why it did not go on.
type RunStep func(ctx context.Context, prefix string, own *scope.Scope, step plan.Step) error

// StepsOf reads the question a research step asks and whether that is untrusted.
func StepsOf(step *plan.Step, path string, around *scope.Scope, run RunStep) *Steps {
	s := &Steps{step: step, path: path, scope: around, run: run, untrusted: around.ReadsUntrusted(step.Reads)}
	if len(step.Reads) > 0 {
		s.question, _ = around.Lookup(step.Reads[0])
	}
	return s
}

// one runs one step and gives its output.
func (s *Steps) one(ctx context.Context, prefix string, own *scope.Scope, step plan.Step) (any, error) {
	if err := s.run(ctx, prefix, own, step); err != nil {
		return nil, err
	}
	value, _ := own.Lookup(step.ID)
	return value, nil
}

func (s *Steps) asked(round int) *scope.Scope {
	own := s.scope.Child()
	own.Set(NameQuestion, s.question, s.untrusted)
	own.Set(NameRound, round, false)
	return own
}

func (s *Steps) roundPath(round int) string { return s.path + "/r" + strconv.Itoa(round) }

// Split gives a round's small questions.
func (s *Steps) Split(ctx context.Context, round int, previous any) ([]string, error) {
	own := s.asked(round)
	own.Set(NamePrevious, previous, true)
	value, err := s.one(ctx, s.roundPath(round), own, s.step.Steps[0])
	if err != nil {
		return nil, err
	}
	return QuestionsOf(value), nil
}

// Branch answers one small question.
func (s *Steps) Branch(ctx context.Context, round int, key, small string) (any, error) {
	own := s.scope.Child()
	own.Set(loop.NameItem, small, true)
	return s.one(ctx, s.roundPath(round)+"/"+loop.Segment(key), own, s.step.Steps[1])
}

// Join takes the round's answers and gaps.
func (s *Steps) Join(ctx context.Context, round int, answers []Answer, gaps []Gap) (Joined, error) {
	own := s.asked(round)
	own.Set(NameAnswers, Plain(answers), true)
	own.Set(NameGaps, Plain(gaps), true)
	value, err := s.one(ctx, s.roundPath(round), own, s.step.Steps[2])
	if err != nil {
		return Joined{}, err
	}
	return JoinedOf(value), nil
}
