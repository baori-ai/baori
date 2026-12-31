package research_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/research"
	"github.com/baori-ai/baori/runtime/internal/engine/scope"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

func TestEachOfTheThreeStepsRunsUnderItsRoundOnAContextOfItsOwn(t *testing.T) {
	step := &plan.Step{Reads: []string{"input.topic"}, Steps: []plan.Step{{ID: "split"}, {ID: branch}, {ID: "join"}}}
	around := scope.New(map[string]any{"topic": "tides"}, nil)
	ran := []string{}
	own := research.StepsOf(step, "find", around, func(_ context.Context, at string, sc *scope.Scope, s plan.Step) error {
		ran = append(ran, at+":"+s.ID)
		if question, _ := sc.Lookup(research.NameQuestion); s.ID != branch && question != "tides" {
			t.Errorf("%s was asked %v", s.ID, question)
		}
		sc.Set(s.ID, map[string]any{"questions": []any{why}, "answer": "the moon"}, false)
		return nil
	})
	ctx := context.Background()
	if questions, err := own.Split(ctx, 1, nil); err != nil || !slices.Equal(questions, []string{why}) {
		t.Errorf("split gave %v, %v", questions, err)
	}
	if _, err := own.Branch(ctx, 1, why, why); err != nil {
		t.Error(err)
	}
	joined, err := own.Join(ctx, 1, []research.Answer{{Question: why}}, nil)
	if err != nil || !reflect.DeepEqual(joined, research.Joined{Answer: "the moon"}) {
		t.Errorf("join gave %+v, %v", joined, err)
	}
	if want := []string{"find/r1:split", "find/r1/why:branch", "find/r1:join"}; !slices.Equal(ran, want) {
		t.Errorf("ran %v, want %v", ran, want)
	}
}

func TestAStepThatDidNotGoOnEndsItsRoundWithItsOwnError(t *testing.T) {
	step := &plan.Step{Steps: []plan.Step{{ID: "split"}, {ID: branch}, {ID: "join"}}}
	own := research.StepsOf(step, "find", scope.New(nil, nil),
		func(context.Context, string, *scope.Scope, plan.Step) error { return errStep })
	_, split := own.Split(context.Background(), 2, nil)
	_, join := own.Join(context.Background(), 2, nil, nil)
	if !errors.Is(split, errStep) || !errors.Is(join, errStep) {
		t.Errorf("got %v and %v", split, join)
	}
}

const (
	why    = "why"
	branch = "branch"
)

var errStep = errors.New("the step did not finish")
