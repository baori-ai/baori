package worker

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// conditionResultKey is the one key a /condition answer's result is read from.
const conditionResultKey = "result"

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
// false, which would skip an approval, and never a true. The result is read by its exact key, as the JSON.parse of the
// worker reads it, because encoding/json would also take a case variant of it into a struct field.
func (c *Client) Condition(ctx context.Context, req wire.ConditionRequest) (wire.ConditionResponse, error) {
	var answer map[string]json.RawMessage
	if err := c.post(ctx, call{path: "/condition", body: req, into: &answer}); err != nil {
		return wire.ConditionResponse{}, err
	}
	var result *bool
	if err := json.Unmarshal(answer[conditionResultKey], &result); err != nil || result == nil {
		return wire.ConditionResponse{}, fmt.Errorf(
			"worker at %s answered /condition with no boolean result: %w", c.base, wire.ErrNoAnswer,
		)
	}
	return wire.ConditionResponse{Result: *result}, nil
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
