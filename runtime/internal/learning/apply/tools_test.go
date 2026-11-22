package apply_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/builtin"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/hooks"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/apply"
	"github.com/baori-ai/baori/runtime/internal/learning/replay"
	memwire "github.com/baori-ai/baori/runtime/internal/memory/wire"
)

type echoRunner struct{}

func (echoRunner) Run(_ context.Context, t replay.Trial) (json.RawMessage, error) {
	if len(t.Candidate.Knowledge)+len(t.Candidate.Memory) == 0 {
		return t.Case.Output, nil
	}
	return json.RawMessage(`{"changed":true}`), nil
}

func registry(t *testing.T, w *world) *builtin.Registry {
	t.Helper()
	w.deps.Replay.Runner = echoRunner{}
	r := builtin.New()
	if err := apply.Register(r, w.deps); err != nil {
		t.Fatal(err)
	}
	return r
}

func call(t *testing.T, r *builtin.Registry, name, input string) (any, error) {
	t.Helper()
	ctx := builtin.WithCaller(context.Background(), builtin.Caller{Tenant: tenant, Agent: apply.Momo, Run: momoRun})
	return r.Call(ctx, connections.Tool{Connection: builtin.Connection, Name: name}, json.RawMessage(input))
}

func expectRegistered(t *testing.T, r *builtin.Registry) {
	t.Helper()
	tools := r.Tools()
	if len(tools) != 2 {
		t.Fatalf("registered %+v", tools)
	}
	expect(t, tools[0].Name == apply.ToolApply && tools[0].Access == builtin.AccessWrite, "lessons.apply is %+v", tools[0])
	replayTool := tools[1]
	expect(t, replayTool.Name == apply.ToolReplay && replayTool.Access == builtin.AccessRead, "replay is %+v", replayTool)
}

// TestTheApplyToolsAreMomosAndWorkThroughTheRegistry registers both tools for Momo only and calls each.
func TestTheApplyToolsAreMomosAndWorkThroughTheRegistry(t *testing.T) {
	w := newWorld(t)
	r := registry(t, w)
	expectRegistered(t, r)
	expect(t, apply.Register(r, w.deps) != nil, "the tools registered twice")
	ctx := builtin.WithCaller(context.Background(), builtin.Caller{Tenant: tenant, Agent: agent, Run: "r"})
	_, err := r.Call(ctx, connections.Tool{Connection: builtin.Connection, Name: apply.ToolApply}, nil)
	expect(t, errors.Is(err, builtin.ErrNotOffered), "a customer agent reached lessons.apply: %v", err)
	w.propose(t, knowledge(1, learning.StateApproved))
	out, err := call(t, r, apply.ToolApply, `{"lessons":["L-01"],"rewrites":[{"set":"policies","documents":[`+
		`{"id":"refunds","text":"Rule 1 of refunds holds.","lessons":["L-01"]}]}]}`)
	if err != nil {
		t.Fatal(err)
	}
	expectRewritten(t, out.(apply.Result), 1)
	expect(t, w.live(t, textOf(1)), "the applied lesson is not live")
	_, err = call(t, r, apply.ToolApply, `{`)
	expect(t, err != nil, "a broken input was applied")
}

func keepCases(t *testing.T, w *world) {
	t.Helper()
	for _, c := range []learning.Case{
		{Agent: agent, Run: "run_L-01", Sort: learning.SortExposing, Output: json.RawMessage(`{"changed":false}`)},
		{Agent: agent, Run: "run_k", Sort: learning.SortKept, Output: json.RawMessage(`{"changed":true}`)},
	} {
		if err := w.cases.Keep(context.Background(), tenant, c); err != nil {
			t.Fatal(err)
		}
	}
}

func card(t *testing.T, r *builtin.Registry, input string) apply.Card {
	t.Helper()
	out, err := call(t, r, apply.ToolReplay, input)
	if err != nil {
		t.Fatalf("lessons.replay of %s: %v", input, err)
	}
	return out.(apply.Card)
}

func expectRefusedReplays(t *testing.T, r *builtin.Registry, inputs ...string) {
	t.Helper()
	for _, input := range inputs {
		_, err := call(t, r, apply.ToolReplay, input)
		expect(t, err != nil, "%s replayed", input)
	}
}

// TestTheReplayToolGivesTheProofCard replays a knowledge and a memory lesson through the tool.
func TestTheReplayToolGivesTheProofCard(t *testing.T) {
	w := newWorld(t)
	r := registry(t, w)
	keepCases(t, w)
	w.propose(t, knowledge(1, learning.StateApproved))
	w.propose(t, memoryLesson(2, "customers|customer|d1"))
	w.propose(t, memoryLesson(3, "nowhere"))
	got := card(t, r, `{"lesson":"L-01"}`)
	expect(t, got.Passed && got.Exposing == 1 && got.Kept == 1, "the card is %+v", got)
	expect(t, strings.Contains(got.Diff, "run run_L-01"), "the difference is %q", got.Diff)
	expect(t, card(t, r, `{"lesson":"L-01","documents":[{"id":"x","text":"y"}]}`).Passed, "documents did not pass")
	expect(t, card(t, r, `{"lesson":"L-02"}`).Kept == 1, "a memory replay ran no kept case")
	expectRefusedReplays(t, r, `{`, `{"lesson":"L-99"}`, `{"lesson":"L-03"}`)
	w.propose(t, agentLesson(4, learning.KindPrompt, "prompt"))
	_, err := call(t, r, apply.ToolReplay, `{"lesson":"L-04"}`)
	expect(t, errors.Is(err, replay.ErrAgentLesson), "an agent lesson replayed: %v", err)
	w.deps.Lessons = brokenLessons{Lessons: w.lessons, read: true}
	expectRefusedReplays(t, registry(t, w), `{"lesson":"L-01"}`)
}

// TestABriefTitleIsTheFirstLineCut keeps a ticket title to its first line and its length.
func TestABriefTitleIsTheFirstLineCut(t *testing.T) {
	l := learning.Lesson{ID: "L-1", Text: strings.Repeat("é", apply.TitleLength+5)}
	if got := apply.BriefOf(l, nil).Title; len([]rune(got)) != apply.TitleLength {
		t.Errorf("the title has %d characters", len([]rune(got)))
	}
}

// racing is a layer whose record moved on: its put loses the race, or its record cannot be read.
type racing struct {
	hooks.Layer
	unreadable bool
}

func (r racing) Get(ctx context.Context, key memwire.Key) (memwire.Record, bool, error) {
	if r.unreadable {
		return memwire.Record{}, false, errDown
	}
	return r.Layer.Get(ctx, key)
}

func (r racing) Put(context.Context, memwire.Put, hooks.Provenance) (memwire.PutResult, error) {
	return memwire.PutResult{Outcome: memwire.OutcomeConflict, Version: 7}, nil
}

// TestAMemoryRecordThatMovedIsNotOverwritten fails the read of a record and loses the race of its put.
func TestAMemoryRecordThatMovedIsNotOverwritten(t *testing.T) {
	w := newWorld(t)
	w.propose(t, memoryLesson(1, "customers|customer|d1"))
	w.deps.Layer = racing{Layer: w.layer}
	if result := w.apply(t, apply.Request{Lessons: []string{lessonID(1)}}); len(result.Failed) != 1 {
		t.Errorf("a lost race gave %+v", result)
	}
	w.deps.Layer = racing{Layer: w.layer, unreadable: true}
	if result := w.apply(t, apply.Request{Lessons: []string{lessonID(1)}}); len(result.Failed) != 1 {
		t.Errorf("an unreadable record gave %+v", result)
	}
}
