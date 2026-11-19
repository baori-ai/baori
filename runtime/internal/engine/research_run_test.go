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

// researching wires the ask, split, branch and join of the research step: a branch named slow passes its deadline.
func (b *bench) researching(joins *[]map[string]any) {
	b.stub.On("ask", givesOutput(map[string]any{"question": "who makes the part?"}))
	b.stub.On("looked.parts", workertest.Script{Execute: func(_ context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
		if req.Context["round"] == 1.0 || req.Context["round"] == 1 {
			return wire.ExecuteResponse{Output: map[string]any{"questions": []any{"maker", "slow"}}}, nil
		}
		return wire.ExecuteResponse{Output: map[string]any{"questions": []any{"maker again"}}}, nil
	}})
	b.stub.On("looked.part", workertest.Script{Execute: func(ctx context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
		if req.Context["item"] == "slow" {
			select {
			case <-time.After(time.Hour):
			case <-ctx.Done():
			}
		}
		return wire.ExecuteResponse{Output: map[string]any{"answer": fmt.Sprint(req.Context["item"], " found")}}, nil
	}})
	b.stub.On("looked.joined", workertest.Script{Execute: func(_ context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
		*joins = append(*joins, req.Context)
		if len(*joins) == 1 {
			return wire.ExecuteResponse{Output: map[string]any{"again": true}}, nil
		}
		return wire.ExecuteResponse{Output: map[string]any{"answer": "Acme makes it"}}, nil
	}})
}

func TestAC23AResearchStepRunsASecondRoundWhenTheJoinAsksAndRecordsEachRound(t *testing.T) {
	inBubble(t, func(b *bench) {
		var joins []map[string]any
		b.researching(&joins)
		runID := b.runToRest(planOf(b.t, questionStep, researchStep(3)), nil)
		if got := b.status(runID); got != store.RunCompleted {
			b.t.Fatalf("status: got %s", got)
		}
		if len(joins) != 2 {
			b.t.Fatalf("the join ran %d times, want 2", len(joins))
		}
		gaps, _ := joins[0]["gaps"].([]any)
		answers, _ := joins[0]["answers"].([]any)
		if len(answers) != 1 || len(gaps) != 1 || !reflect.DeepEqual(gaps[0], map[string]any{
			"question": "slow", "reason": "late: past its deadline of 30s",
		}) {
			b.t.Fatalf("the first join saw answers %v and gaps %v", answers, gaps)
		}
		var rounds []string
		for _, event := range b.events(runID) {
			if event.Name == events.NameResearchRound {
				rounds = append(rounds, fmt.Sprint(event.Value["round"], " ", event.Value["outcome"]))
			}
		}
		if !reflect.DeepEqual(rounds, []string{"1 again", "2 answered"}) {
			b.t.Fatalf("research.round events: %v", rounds)
		}
		looked, _ := b.stepResult(runID, "looked").Output.(map[string]any)
		if looked["answer"] != "Acme makes it" || looked["rounds"] != 2.0 {
			b.t.Fatalf("the research output is %v", looked)
		}
		b.expectValidStream(runID)
	})
}

func TestAC23AFailedSplitFailsTheResearchStepAndAJoinWithNoAnswerFieldIsTheAnswer(t *testing.T) {
	inBubble(t, func(b *bench) {
		b.stub.On("ask", givesOutput(map[string]any{"question": "q"}))
		b.stub.On("looked.parts", workertest.Script{Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			return wire.ExecuteResponse{}, fmt.Errorf("the split broke")
		}})
		runID := b.runToRest(planOf(b.t, questionStep, researchStep(1)), nil)
		if got := b.status(runID); got != store.RunFailed {
			b.t.Fatalf("status: got %s", got)
		}
	})
	inBubble(t, func(b *bench) {
		b.stub.On("ask", givesOutput(map[string]any{"question": "q"}))
		b.stub.On("looked.parts", givesOutput(map[string]any{"questions": []any{"a"}}))
		b.stub.On("looked.part", givesOutput(map[string]any{"answer": "A"}))
		b.stub.On("looked.joined", givesOutput(map[string]any{"summary": "all of it"}))
		runID := b.runToRest(planOf(b.t, questionStep, researchStep(1)), nil)
		looked, _ := b.stepResult(runID, "looked").Output.(map[string]any)
		if b.status(runID) != store.RunCompleted || !reflect.DeepEqual(looked["answer"], map[string]any{"summary": "all of it"}) {
			b.t.Fatalf("the research output is %v", looked)
		}
	})
}
