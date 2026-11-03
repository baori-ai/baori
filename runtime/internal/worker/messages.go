package worker

import (
	"context"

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

// Condition evaluates a condition in the worker.
func (c *Client) Condition(ctx context.Context, req wire.ConditionRequest) (wire.ConditionResponse, error) {
	var resp wire.ConditionResponse
	err := c.post(ctx, call{path: "/condition", body: req, into: &resp})
	return resp, err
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
