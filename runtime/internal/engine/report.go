package engine

import (
	"context"
	"log/slog"

	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// report tells the worker what a memory or search line did in a run that is not live, so a test can assert on it and
// the worker can record that a remember was only a would remember. A worker that does not take it is logged and the
// run goes on.
func (r *runner) report(ctx context.Context, a at, req wire.ReportRequest) {
	if r.e.options.Mode == ModeLive {
		return
	}
	req.Agent, req.Path = r.top.Agent, a.path
	if _, err := r.worker().Report(ctx, req); err != nil {
		r.e.options.Logger.Warn("the worker did not take a report", slog.String("runId", r.run.ID),
			slog.String("step", a.path), slog.Any("error", err))
	}
}

// memoryReport is what a memory line reports: the subject id, what a recall found and what a remember wrote.
func memoryReport(line memorystep.Line, output map[string]any) wire.ReportRequest {
	req := wire.ReportRequest{Memory: line.Step.Memory, Verb: line.Step.Verb, Subject: line.Subject}
	switch line.Step.Verb {
	case plan.VerbRecall:
		req.Fields = output
	case plan.VerbRemember:
		req.Fields = line.With
	}
	return req
}

// searchReport is what a search reports: the question asked and how many passages came back.
func searchReport(line knowledgestep.Line, passages int) wire.ReportRequest {
	return wire.ReportRequest{
		Set: line.Step.Set, Verb: "search", Subject: line.Subject, Question: line.Question, Passages: passages,
	}
}
