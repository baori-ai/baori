package worker

import (
	"context"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// Map asks the worker for a step's input.
func (c *Client) Map(ctx context.Context, req wire.MapRequest) (wire.MapResponse, error) {
	var resp wire.MapResponse
	err := c.post(ctx, call{path: "/map", body: req, into: &resp})
	return resp, err
}

// Execute runs a tool, code or notification body in the worker.
func (c *Client) Execute(ctx context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
	var resp wire.ExecuteResponse
	err := c.post(ctx, call{path: "/execute", body: req, into: &resp})
	return resp, err
}

// Condition evaluates a condition in the worker. An answer with no boolean result is no usable answer: it is never a
// false, which would skip an approval, and never a true. The client's decode has already refused a case variant of it.
func (c *Client) Condition(ctx context.Context, req wire.ConditionRequest) (wire.ConditionResponse, error) {
	var answer struct {
		Result *bool `json:"result"`
	}
	if err := c.post(ctx, call{path: "/condition", body: req, into: &answer}); err != nil {
		return wire.ConditionResponse{}, err
	}
	if answer.Result == nil {
		return wire.ConditionResponse{}, fmt.Errorf(
			"worker at %s answered /condition with no boolean result: %w", c.base, wire.ErrNoAnswer,
		)
	}
	return wire.ConditionResponse{Result: *answer.Result}, nil
}

// Output asks the worker for an agent's output.
func (c *Client) Output(ctx context.Context, req wire.OutputRequest) (wire.OutputResponse, error) {
	var resp wire.OutputResponse
	err := c.post(ctx, call{path: "/output", body: req, into: &resp})
	return resp, err
}

// Fake asks the worker for an AI step's faked answer.
func (c *Client) Fake(ctx context.Context, req wire.FakeRequest) (wire.FakeResponse, error) {
	var resp wire.FakeResponse
	err := c.post(ctx, call{path: "/fake", body: req, into: &resp})
	return resp, err
}

// Reconcile asks the worker what happened to an operation.
func (c *Client) Reconcile(ctx context.Context, req wire.ReconcileRequest) (wire.ReconcileResponse, error) {
	var resp wire.ReconcileResponse
	err := c.post(ctx, call{path: "/reconcile", body: req, into: &resp})
	return resp, err
}

// Check asks a slow tool's check whether its outside job finished.
func (c *Client) Check(ctx context.Context, req wire.CheckRequest) (wire.CheckResponse, error) {
	var resp wire.CheckResponse
	err := c.post(ctx, call{path: "/check", body: req, into: &resp})
	return resp, err
}

// Report tells the worker what a memory or search line did in a run that is not live.
func (c *Client) Report(ctx context.Context, req wire.ReportRequest) (wire.ReportResponse, error) {
	var resp wire.ReportResponse
	err := c.post(ctx, call{path: "/report", body: req, into: &resp})
	return resp, err
}
