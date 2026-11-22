package replay_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine"
	kwire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/learningtest"
	"github.com/baori-ai/baori/runtime/internal/learning/replay"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store/storetest"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	setPolicies = "policies"
	docRefunds  = "refunds"
	fieldTone   = "tone"
	toneWarm    = "warm"
	tenant      = "acme"
	agent       = "refund"
	tracker     = "tracker"
	search      = "tracker/search-issues"
	exposed     = "run_exposed"
	keptRun     = "run_kept"
	bareRun     = "run_bare"
	policy      = "Digital goods are refunded within 14 days."
	planText    = `{"plan":1,"agent":"refund","version":"1.0.0","connections":["tracker:read"],` +
		`"output":{"type":"object"},"steps":[{"id":"search","kind":"tool","tool":"tracker/search-issues",` +
		`"access":"read","connection":"tracker","hosts":["mcp.tracker.example"]}]}`
)

type liveSpy struct {
	mu    sync.Mutex
	calls int
}

func (l *liveSpy) Call(context.Context, connections.Tool, any) (any, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls++
	return map[string]any{"live": true}, nil
}

func trackerTable() (*connections.Table, *connections.Tools) {
	object := json.RawMessage(`{"type":"object"}`)
	table := &connections.Table{Format: connections.Format, Connections: map[string]connections.Connection{
		tracker: {
			Driver: connections.DriverMCP, Hosts: []string{"mcp.tracker.example"},
			Settings: map[string]any{"url": "https://mcp.tracker.example/mcp"},
		},
	}}
	tools := &connections.Tools{Format: connections.ToolsFormat, Tools: map[string]connections.Tool{
		search: {
			Connection: tracker, Source: connections.SourceMCP, Access: "read", Name: "search_issues",
			Input: object, Output: object, Hash: "sha256:" + strings.Repeat("5f", 32),
		},
	}}
	return table, tools
}

func policyOf(c replay.Candidate) string {
	for _, doc := range c.Knowledge {
		for _, p := range doc.Passages {
			if p.Text == policy {
				return "14 days"
			}
		}
	}
	return "none"
}

func engineRunner(t *testing.T, live *liveSpy) replay.EngineRunner {
	t.Helper()
	table, tools := trackerTable()
	return replay.EngineRunner{
		Plan: func(context.Context, string) (*plan.Plan, error) {
			return plan.Decode(strings.NewReader(planText))
		},
		Options: func(_ context.Context, trial replay.Trial) (engine.Options, error) {
			stub := workertest.New()
			stub.On("", workertest.Script{Output: func(req wire.OutputRequest) (wire.OutputResponse, error) {
				return wire.OutputResponse{Output: map[string]any{
					"found": req.Context["search"], "policy": policyOf(trial.Candidate),
				}}, nil
			}})
			return engine.Options{
				Store: storetest.Open(t), Worker: stub, Connections: table, Tools: tools, Connector: live,
				Logger: slog.New(slog.DiscardHandler),
			}, nil
		},
	}
}

func caseOf(run, sort, answers, output string) learning.Case {
	return learning.Case{
		Agent: agent, Run: run, Sort: sort, Input: json.RawMessage(`{}`), Answers: json.RawMessage(answers),
		Output: json.RawMessage(output),
	}
}

func keptCases(t *testing.T, extra ...learning.Case) *learningtest.Cases {
	t.Helper()
	cases := learningtest.NewCases()
	all := append([]learning.Case{
		caseOf(exposed, learning.SortExposing, `[{"tool":"search_issues","output":{"issues":1}}]`,
			`{"found":{"issues":1},"policy":"none"}`),
		caseOf("run_other", learning.SortExposing, `[]`, `{}`),
		caseOf(keptRun, learning.SortKept, `[{"tool":"search_issues","connection":"tracker","output":{"issues":2}}]`,
			`{"policy":"14 days","found":{"issues":2}}`),
	}, extra...)
	for _, c := range all {
		if err := cases.Keep(context.Background(), tenant, c); err != nil {
			t.Fatal(err)
		}
	}
	return cases
}

func knowledgeLesson() learning.Lesson {
	return learning.Lesson{
		ID: "L-01", Agent: agent, Kind: learning.KindKnowledge, Path: learning.PathData, Text: policy,
		Target: setPolicies, Evidence: learning.Evidence{Runs: []string{exposed}},
	}
}

func candidate() replay.Candidate {
	return replay.Candidate{Knowledge: []kwire.Document{{
		Set: setPolicies, Document: docRefunds, Passages: []kwire.Passage{{Text: policy}},
	}}}
}

// @obligation AC-73
// TestReplayUsesRecordedAnswersOnly replays a knowledge lesson's exposing case and a kept case through the engine
// with the candidate in place: the tool answers come from the records, the live caller is never called, the
// exposing case changed, the kept case did not, and the exact difference is given.
func TestReplayUsesRecordedAnswersOnly(t *testing.T) {
	live := &liveSpy{}
	r := replay.Replayer{Runner: engineRunner(t, live), Cases: keptCases(t)}
	proof, err := r.Prove(context.Background(), tenant, knowledgeLesson(), candidate())
	if err != nil {
		t.Fatal(err)
	}
	if live.calls != 0 {
		t.Fatalf("a replay made %d live tool calls", live.calls)
	}
	if !proof.Passed || len(proof.Exposing) != 1 || len(proof.Kept) != 1 {
		t.Fatalf("the proof is %+v", proof)
	}
	if !strings.Contains(string(proof.Exposing[0].After), `"issues":1`) {
		t.Errorf("the exposing case did not get its recorded answer: %s", proof.Exposing[0].After)
	}
	want := "run run_exposed\n" + `-   "policy": "none"` + "\n" + `+   "policy": "14 days"` + "\n"
	if proof.Diff != want {
		t.Errorf("the difference is\n%s\nwant\n%s", proof.Diff, want)
	}
}

// TestACallWithNoRecordIsRefusedAndTheKeptCaseFails replays without the candidate and with a kept case that recorded
// no answer: its call is refused, never made live, so the run fails and the proof does not pass.
func TestACallWithNoRecordIsRefusedAndTheKeptCaseFails(t *testing.T) {
	live := &liveSpy{}
	bare := caseOf(bareRun, learning.SortKept, ``, `{"found":{"issues":3},"policy":"none"}`)
	r := replay.Replayer{Runner: engineRunner(t, live), Cases: keptCases(t, bare)}
	proof, err := r.Prove(context.Background(), tenant, knowledgeLesson(), replay.Candidate{})
	if err != nil {
		t.Fatal(err)
	}
	if proof.Passed || live.calls != 0 {
		t.Fatalf("passed %v with %d live calls", proof.Passed, live.calls)
	}
	if proof.Exposing[0].Passed || proof.Kept[0].Passed || !strings.Contains(proof.Diff, "replayStatus") {
		t.Errorf("the proof is %+v", proof)
	}
}

// TestAnAgentLessonIsNotReplayedButItsCasesAttach holds the agent change limit: no replay, the cases go along.
func TestAnAgentLessonIsNotReplayedButItsCasesAttach(t *testing.T) {
	r := replay.Replayer{Runner: engineRunner(t, &liveSpy{}), Cases: keptCases(t)}
	lesson := knowledgeLesson()
	lesson.Kind = learning.KindRule
	_, err := r.Prove(context.Background(), tenant, lesson, replay.Candidate{})
	if !errors.Is(err, replay.ErrAgentLesson) {
		t.Fatalf("an agent lesson replayed: %v", err)
	}
	cases, err := r.Attach(context.Background(), tenant, lesson)
	if err != nil || len(cases) != 2 || cases[0].Run != exposed || cases[1].Run != keptRun {
		t.Fatalf("attached %+v %v", cases, err)
	}
}
