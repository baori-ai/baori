package engine_test

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const questionStep = `{"id":"ask","kind":"code","step":"q"}`

func researchStep(rounds int) string {
	return fmt.Sprintf(`{"id":"looked","kind":"research","reads":["ask.question"],"rounds":%d,"branches":10,`+
		`"branchWithin":"30s","steps":[{"id":"parts","kind":"code","step":"s"},`+
		`{"id":"part","kind":"code","step":"b"},{"id":"joined","kind":"code","step":"j"}]}`, rounds)
}

func givesOutput(output map[string]any) workertest.Script {
	return workertest.Script{Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
		return wire.ExecuteResponse{Output: output}, nil
	}}
}

// The fields the research step's own steps give and read.
const (
	keyQuestion  = "question"
	keyQuestions = "questions"
	keyAnswer    = "answer"
	keySummary   = "summary"
	slowBranch   = "slow"
)

// researching wires the ask, split, branch and join of the research step: a branch named slow passes its deadline.
func (b *bench) researching(joins *[]map[string]any) {
	b.stub.On("ask", givesOutput(map[string]any{keyQuestion: "who makes the part?"}))
	split := func(_ context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
		if req.Context["round"] == 1.0 || req.Context["round"] == 1 {
			return wire.ExecuteResponse{Output: map[string]any{keyQuestions: []any{"maker", slowBranch}}}, nil
		}
		return wire.ExecuteResponse{Output: map[string]any{keyQuestions: []any{"maker again"}}}, nil
	}
	branch := func(ctx context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
		if req.Context["item"] == slowBranch {
			select {
			case <-time.After(time.Hour):
			case <-ctx.Done():
			}
		}
		return wire.ExecuteResponse{Output: map[string]any{keyAnswer: fmt.Sprint(req.Context["item"], " found")}}, nil
	}
	join := func(_ context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
		*joins = append(*joins, req.Context)
		if len(*joins) == 1 {
			return wire.ExecuteResponse{Output: map[string]any{"again": true}}, nil
		}
		return wire.ExecuteResponse{Output: map[string]any{keyAnswer: "Acme makes it"}}, nil
	}
	b.stub.On("looked.parts", workertest.Script{Execute: split})
	b.stub.On("looked.part", workertest.Script{Execute: branch})
	b.stub.On("looked.joined", workertest.Script{Execute: join})
}

func TestAC23AResearchStepRunsASecondRoundWhenTheJoinAsksAndRecordsEachRound(t *testing.T) {
	inBubble(t, func(b *bench) {
		var joins []map[string]any
		b.researching(&joins)
		runID := b.runToRest(planOf(b.t, questionStep, researchStep(3)), nil)
		if got := b.status(runID); got != store.RunCompleted {
			b.t.Fatalf("status: got %s", got)
		}
		firstJoinSawTheGap(b, joins)
		if rounds := researchRounds(b, runID); !reflect.DeepEqual(rounds, []string{"1 again", "2 answered"}) {
			b.t.Fatalf("research.round events: %v", rounds)
		}
		looked, _ := b.stepResult(runID, "looked").Output.(map[string]any)
		if looked[keyAnswer] != "Acme makes it" || looked["rounds"] != 2.0 {
			b.t.Fatalf("the research output is %v", looked)
		}
		b.expectValidStream(runID)
	})
}

// firstJoinSawTheGap checks the join ran twice, and the first saw the one answer and the slow branch's named gap.
func firstJoinSawTheGap(b *bench, joins []map[string]any) {
	b.t.Helper()
	if len(joins) != 2 {
		b.t.Fatalf("the join ran %d times, want 2", len(joins))
	}
	gaps, _ := joins[0]["gaps"].([]any)
	answers, _ := joins[0]["answers"].([]any)
	if len(answers) != 1 || len(gaps) != 1 || !reflect.DeepEqual(gaps[0], map[string]any{
		keyQuestion: slowBranch, "reason": "late: past its deadline of 30s",
	}) {
		b.t.Fatalf("the first join saw answers %v and gaps %v", answers, gaps)
	}
}

// researchRounds lists each research.round event of a run as its number and outcome.
func researchRounds(b *bench, runID string) []string {
	var rounds []string
	for _, event := range b.events(runID) {
		if event.Name == events.NameResearchRound {
			rounds = append(rounds, fmt.Sprint(event.Value["round"], " ", event.Value["outcome"]))
		}
	}
	return rounds
}

func TestAC23AFailedSplitFailsTheResearchStepAndAJoinWithNoAnswerFieldIsTheAnswer(t *testing.T) {
	inBubble(t, func(b *bench) {
		b.stub.On("ask", givesOutput(map[string]any{keyQuestion: "q"}))
		broken := func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			return wire.ExecuteResponse{}, fmt.Errorf("the split broke")
		}
		b.stub.On("looked.parts", workertest.Script{Execute: broken})
		runID := b.runToRest(planOf(b.t, questionStep, researchStep(1)), nil)
		if got := b.status(runID); got != store.RunFailed {
			b.t.Fatalf("status: got %s", got)
		}
	})
	inBubble(t, func(b *bench) {
		b.stub.On("ask", givesOutput(map[string]any{keyQuestion: "q"}))
		b.stub.On("looked.parts", givesOutput(map[string]any{keyQuestions: []any{"a"}}))
		b.stub.On("looked.part", givesOutput(map[string]any{keyAnswer: "A"}))
		b.stub.On("looked.joined", givesOutput(map[string]any{keySummary: "all of it"}))
		runID := b.runToRest(planOf(b.t, questionStep, researchStep(1)), nil)
		looked, _ := b.stepResult(runID, "looked").Output.(map[string]any)
		whole := map[string]any{keySummary: "all of it"}
		if b.status(runID) != store.RunCompleted || !reflect.DeepEqual(looked[keyAnswer], whole) {
			b.t.Fatalf("the research output is %v", looked)
		}
	})
}
