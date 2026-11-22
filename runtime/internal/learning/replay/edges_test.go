package replay_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/replay"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

var errDown = errors.New("down")

func TestRecordedAnswersAreServedInOrderAndCounted(t *testing.T) {
	answers := `[{"tool":"a","output":1},{"tool":"a","output":2},{"tool":"b","output":"x"}]`
	r, err := replay.NewRecorded(json.RawMessage(answers))
	if err != nil {
		t.Fatal(err)
	}
	tool := connections.Tool{Name: "a", Connection: "c"}
	first, _ := r.Call(context.Background(), tool, nil)
	second, _ := r.Call(context.Background(), tool, nil)
	_, third := r.Call(context.Background(), tool, nil)
	if first != 1.0 || second != 2.0 || !errors.Is(third, replay.ErrNotRecorded) {
		t.Fatalf("got %v %v %v", first, second, third)
	}
	if served, refused := r.Counts(); served != 2 || refused != 1 {
		t.Errorf("counted %d served and %d refused", served, refused)
	}
	if _, err := replay.NewRecorded(json.RawMessage(`{`)); err == nil {
		t.Error("broken answers were read")
	}
	broken, _ := replay.NewRecorded(json.RawMessage(`[{"tool":"a"}]`))
	if _, err := broken.Call(context.Background(), connections.Tool{Name: "a"}, nil); err == nil {
		t.Error("an answer with no output was served")
	}
	other, _ := replay.NewRecorded(json.RawMessage(`[{"tool":"a","connection":"d","output":1}]`))
	if _, err := other.Call(context.Background(), tool, nil); !errors.Is(err, replay.ErrNotRecorded) {
		t.Errorf("an answer of another connection was served: %v", err)
	}
}

type brokenCases struct {
	failOn string
}

func (b brokenCases) Keep(context.Context, string, learning.Case) error { return nil }

func (b brokenCases) Cases(_ context.Context, _, _, sort string, _ int) ([]learning.Case, error) {
	if sort == b.failOn {
		return nil, errDown
	}
	return []learning.Case{caseOf(exposed, sort, `{`, `{}`)}, nil
}

type fixedRunner struct {
	out json.RawMessage
	err error
}

func (f fixedRunner) Run(context.Context, replay.Trial) (json.RawMessage, error) { return f.out, f.err }

func TestProveNamesEveryFailure(t *testing.T) {
	ctx, lesson := context.Background(), knowledgeLesson()
	for name, r := range map[string]replay.Replayer{
		"exposing cases": {Runner: fixedRunner{}, Cases: brokenCases{failOn: learning.SortExposing}},
		"kept cases":     {Runner: fixedRunner{}, Cases: brokenCases{failOn: learning.SortKept}},
		"bad answers":    {Runner: fixedRunner{}, Cases: brokenCases{}},
		"runner":         {Runner: fixedRunner{err: errDown}, Cases: keptCases(t)},
	} {
		if _, err := r.Prove(ctx, tenant, lesson, replay.Candidate{}); err == nil {
			t.Errorf("%s: a failure gave a proof", name)
		}
	}
	proof, err := replay.Replayer{Runner: fixedRunner{out: json.RawMessage(`not json`)}, Cases: keptCases(t)}.
		Prove(ctx, tenant, lesson, replay.Candidate{})
	if err != nil || proof.Passed || !strings.Contains(proof.Diff, "+ not json") {
		t.Errorf("an output that is not JSON gave %+v %v", proof, err)
	}
}

func refundPlan(context.Context, string) (*plan.Plan, error) {
	return plan.Decode(strings.NewReader(planText))
}

func TestEngineRunnerNamesEveryFailure(t *testing.T) {
	ok := engineRunner(t, &liveSpy{})
	trial := replay.Trial{Agent: agent, Case: caseOf(exposed, learning.SortExposing, `[]`, `{}`)}
	cases := map[string]replay.EngineRunner{
		"plan": {Plan: func(context.Context, string) (*plan.Plan, error) { return nil, errDown }, Options: ok.Options},
		"options": {Plan: refundPlan, Options: func(context.Context, replay.Trial) (engine.Options, error) {
			return engine.Options{}, errDown
		}},
		"no store": {Plan: refundPlan, Options: func(context.Context, replay.Trial) (engine.Options, error) {
			return engine.Options{}, nil
		}},
		"refused plan": {Plan: func(context.Context, string) (*plan.Plan, error) {
			return plan.Decode(strings.NewReader(strings.Replace(planText, `"kind":"tool"`, `"kind":"unknown-kind"`, 1)))
		}, Options: ok.Options},
	}
	for name, runner := range cases {
		if _, err := runner.Run(context.Background(), trial); err == nil {
			t.Errorf("%s: a failure gave an output", name)
		}
	}
	bad := trial
	bad.Case.Input = json.RawMessage(`{`)
	if _, err := ok.Run(context.Background(), bad); err == nil {
		t.Error("a broken input was replayed")
	}
}
