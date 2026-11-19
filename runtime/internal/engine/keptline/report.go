package keptline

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
// run goes on, its error passed through the run's hiding first so no subject id or personal value reaches the log.
func (h Host) report(ctx context.Context, req wire.ReportRequest) {
	if h.Live {
		return
	}
	req.Agent, req.Path = h.Agent, plan.StepPathOf(h.Path)
	if _, err := h.Report(ctx, req); err != nil {
		h.Logger.Warn("the worker did not take a report", slog.String("runId", h.RunID),
			slog.String("step", h.Path), slog.String("error", h.Hidden.Text(err.Error())))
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
