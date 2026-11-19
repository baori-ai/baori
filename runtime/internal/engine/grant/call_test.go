package grant_test

import (
	"context"
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/engine/grant"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

type caller struct {
	output any
	err    error
}

func (c caller) Call(context.Context, connections.Tool, any) (any, error) { return c.output, c.err }

const open = "open"

func callOf(answer caller, told *[]map[string]any) grant.Call {
	tools := trackerTools()
	tool := tools.Tools[createIssue]
	tool.Hash = "sha256:abc"
	tools.Tools[createIssue] = tool
	return grant.Call{
		Step: &plan.Step{
			ID: open, Kind: plan.KindTool, Tool: createIssue, Access: plan.AccessWrite, Connection: tracker,
		},
		Input: map[string]any{titleKey: "Broken"}, Ref: &events.StepRef{ID: open}, Tools: tools,
		Connector: answer, Live: true, Tell: func(value map[string]any) { *told = append(*told, value) },
	}
}

func TestACallThatAnswersGivesItsOutputAndIsToldExecutedWithItsHash(t *testing.T) {
	var told []map[string]any
	call := callOf(caller{output: map[string]any{"id": 7}}, &told)
	answer, err := call.Send(t.Context())
	if err != nil || answer.Output == nil {
		t.Fatalf("got %+v, %v", answer, err)
	}
	call.Ended(answer, nil)
	if len(told) != 1 || told[0]["outcome"] != "executed" || told[0]["source"] != grant.SourceLive ||
		told[0]["hash"] != "sha256:abc" || told[0]["connection"] != tracker {
		t.Fatalf("told %+v", told)
	}
}

func TestAStatedFailureIsTheGuardsAndNoAnswerIsUnknown(t *testing.T) {
	var told []map[string]any
	stated := callOf(caller{err: &connector.Failure{Message: "denied", Untrusted: true}}, &told)
	_, err := stated.Send(t.Context())
	if !grant.StatedUntrusted(err) || err.Error() != "denied" {
		t.Fatalf("got %v", err)
	}
	stated.Ended(wire.ExecuteResponse{}, err)
	_, err = callOf(caller{err: errors.New("reset")}, &told).Send(t.Context())
	if !errors.Is(err, wire.ErrNoAnswer) || grant.StatedUntrusted(err) {
		t.Fatalf("got %v", err)
	}
	if len(told) != 1 || told[0]["outcome"] != "failed" || told[0]["source"] != grant.SourceLive {
		t.Fatalf("told %+v", told)
	}
}

func TestACallTheGuardRefusesIsToldOnceAndNotAgainWhenItEnds(t *testing.T) {
	var told []map[string]any
	call := callOf(caller{}, &told)
	call.Input = map[string]any{"other": true}
	answer, err := call.Send(t.Context())
	call.Ended(answer, err)
	if err == nil || len(told) != 1 || told[0]["outcome"] != "refused" || told[0]["reason"] != err.Error() {
		t.Fatalf("got %v, told %+v", err, told)
	}
	call.Step = &plan.Step{ID: "own", Kind: plan.KindTool, Tool: "own-tool"}
	call.Refused(err)
	call.Live = false
	call.Ended(wire.ExecuteResponse{}, errors.New("no answer"))
	if len(told) != 2 || told[1]["source"] != nil || told[1]["hash"] != nil {
		t.Fatalf("told %+v", told)
	}
}

func TestLiveRefusalNamesAHostOrAToolTheGuardCannotCall(t *testing.T) {
	step := &plan.Step{
		ID: open, Kind: plan.KindTool, Tool: createIssue, Access: plan.AccessWrite, Connection: tracker,
	}
	if err := grant.LiveRefusal(nil, trackerTools(), step, map[string]any{titleKey: "x"}, nil); err == nil {
		t.Fatal("a step with no connections table must be refused")
	}
	table := &connections.Table{Connections: map[string]connections.Connection{tracker: {Hosts: []string{"api.x"}}}}
	if err := grant.LiveRefusal(table, trackerTools(), step, map[string]any{titleKey: "x"}, caller{}); err != nil {
		t.Fatalf("a compiled mcp tool on a held connection: %v", err)
	}
}
