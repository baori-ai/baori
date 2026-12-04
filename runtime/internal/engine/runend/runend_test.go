package runend_test

import (
	"context"
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/runend"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

func TestAC1104AGeneralFailureTakesTheCodeOfWhyTheRunEnded(t *testing.T) {
	none := func() string { return "" }
	spent := func() string { return "the budget is spent" }
	for _, c := range []struct {
		code   string
		cutOff bool
		budget func() string
		want   string
	}{
		{"", false, none, ""},
		{runend.ToolFailed, false, none, runend.ToolFailed},
		{runend.ToolFailed, true, spent, runend.Stopped},
		{"", false, spent, runend.Budget},
		{"store_failed", true, spent, "store_failed"},
	} {
		if got := runend.Code(c.code, c.cutOff, c.budget); got != c.want {
			t.Errorf("Code(%q, %v) = %q, want %q", c.code, c.cutOff, got, c.want)
		}
	}
}

type outputWorker struct {
	seams.Worker
	asked []wire.OutputRequest
	err   error
}

func (w *outputWorker) Output(_ context.Context, req wire.OutputRequest) (wire.OutputResponse, error) {
	w.asked = append(w.asked, req)
	return wire.OutputResponse{Output: "done"}, w.err
}

func TestAC1104AnAgentWithNoOutputIsNotAskedAndAFailedAskNamesTheAgent(t *testing.T) {
	worker := &outputWorker{}
	values := func() map[string]any { return map[string]any{"a": 1} }
	none := &plan.Plan{Agent: "quiet"}
	if got, err := runend.Output(context.Background(), worker, "top", none, "", values); got != nil || err != nil {
		t.Fatalf("an agent with no output gave %v, %v", got, err)
	}
	if len(worker.asked) != 0 {
		t.Fatal("the worker was asked for an output the agent does not declare")
	}
	declared := &plan.Plan{Agent: "child", OutputReads: []string{"a"}}
	got, err := runend.Output(context.Background(), worker, "top", declared, "s1", values)
	if err != nil || got != "done" || worker.asked[0].Agent != "top" || worker.asked[0].Path != "s1" {
		t.Fatalf("the output came back %v, %v after %+v", got, err, worker.asked)
	}
	worker.err = errors.New("down")
	if _, err := runend.Output(context.Background(), worker, "top", declared, "s1", values); err == nil ||
		err.Error() != "asking for the output of child: down" {
		t.Errorf("a failed ask gave %v", err)
	}
}
