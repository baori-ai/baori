package worker_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/worker"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	conformanceAgent = "refund"
	unknownSentence  = "refund has no step at nowhere."
	orderA1001       = "A-1001"
	orderField       = "orderId"
	typeField        = "type"
	orderPath        = "lookups.order"
	amountField      = "amount"
)

// conformanceTarget is the worker the table runs against: the real one at BAORI_WORKER_URL, or the stub scripted to the
// same answers, so npm run test:go always runs the table and asserts the same literals.
func conformanceTarget(t *testing.T) *worker.Client {
	t.Helper()
	if url := os.Getenv("BAORI_WORKER_URL"); url != "" {
		return worker.New(url)
	}
	server := httptest.NewServer(conformanceStub().Handler())
	t.Cleanup(server.Close)
	return worker.New(server.URL)
}

func mapAnswer(input map[string]any, reads ...string) func(wire.MapRequest) (wire.MapResponse, error) {
	return func(wire.MapRequest) (wire.MapResponse, error) {
		return wire.MapResponse{Input: input, Reads: reads}, nil
	}
}

func conditionAnswer(result bool) func(wire.ConditionRequest) (wire.ConditionResponse, error) {
	return func(wire.ConditionRequest) (wire.ConditionResponse, error) {
		return wire.ConditionResponse{Result: result}, nil
	}
}

type executeFunc = func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error)

func executeAnswer(answer wire.ExecuteResponse) executeFunc {
	return func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) { return answer, nil }
}

func outputAnswer(output any) func(wire.OutputRequest) (wire.OutputResponse, error) {
	return func(wire.OutputRequest) (wire.OutputResponse, error) { return wire.OutputResponse{Output: output}, nil }
}

func conformanceStub() *workertest.Stub {
	stub := workertest.New()
	stub.On(orderPath, workertest.Script{
		Map:     mapAnswer(map[string]any{orderField: orderA1001}, "input.orderId"),
		Execute: executeAnswer(wire.ExecuteResponse{Output: orderOutput()}),
	})
	stub.On("largeRefund", workertest.Script{Condition: conditionAnswer(true)})
	stub.On("fourEyes", workertest.Script{Condition: conditionAnswer(false)})
	stub.On("nowhere", workertest.Script{
		Map: func(wire.MapRequest) (wire.MapResponse, error) {
			return wire.MapResponse{}, &wire.CallError{Message: unknownSentence}
		},
	})
	stub.On(typeField, workertest.Script{Fake: func(wire.FakeRequest) (wire.FakeResponse, error) {
		return wire.FakeResponse{Output: map[string]any{typeField: stepPath}, Cost: &events.Cost{}}, nil
	}})
	stub.On("", workertest.Script{Output: outputAnswer(topOutput())})
	stub.On("fraud", workertest.Script{Output: outputAnswer(fraudOutput())})
	stub.On(stepPath, workertest.Script{Reconcile: func(wire.ReconcileRequest) (wire.ReconcileResponse, error) {
		return wire.ReconcileResponse{Outcome: "unknown"}, nil
	}})
	stub.On("refundIssued", workertest.Script{
		Execute: executeAnswer(wire.ExecuteResponse{Preview: "Order A-1001: refunded 120 EUR"}),
	})
	return stub
}

func orderOutput() map[string]any {
	return map[string]any{"id": orderA1001, "total": 140.0, "currency": "EUR", "status": "delivered"}
}

func topOutput() map[string]any {
	return map[string]any{"refunded": true, amountField: 120.0, "reply": "Hi"}
}

func fraudOutput() map[string]any {
	return map[string]any{"ok": true, "score": 0.1, "reason": "No recent refunds"}
}

func refundContext(total float64) map[string]any {
	return map[string]any{
		"input": map[string]any{orderField: orderA1001},
		"order": map[string]any{"id": orderA1001, "total": total},
	}
}

func topContext() map[string]any {
	return map[string]any{stepPath: map[string]any{"ok": true, amountField: 120.0}, "reply": "Hi"}
}

func fraudContext() map[string]any {
	return map[string]any{"verdict": fraudOutput()}
}

func issuedContext() map[string]any {
	return map[string]any{"order": map[string]any{"id": orderA1001}, stepPath: map[string]any{amountField: 120.0}}
}

func same(t *testing.T, what string, got, want any) {
	t.Helper()
	left, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("encoding %s: %v", what, err)
	}
	right, err := json.Marshal(want)
	if err != nil {
		t.Fatalf("encoding %s: %v", what, err)
	}
	if string(left) != string(right) {
		t.Errorf("%s: got %s, want %s", what, left, right)
	}
}

// conformance runs the rows of the table against one worker.
type conformance struct {
	client *worker.Client
}

func (c conformance) health(t *testing.T) {
	if err := c.client.Health(t.Context()); err != nil {
		t.Errorf("got %v", err)
	}
}

func (c conformance) mapOrder(t *testing.T) {
	got, err := c.client.Map(t.Context(), wire.MapRequest{
		Agent: conformanceAgent, Path: orderPath, Context: refundContext(140),
	})
	expectNoError(t, err)
	same(t, "input", got.Input, map[string]any{orderField: orderA1001})
	same(t, "reads", got.Reads, []string{"input.orderId"})
	same(t, "readsPartial", got.ReadsPartial, false)
}

func (c conformance) condition(path string, want bool) func(t *testing.T) {
	return func(t *testing.T) {
		got, err := c.client.Condition(t.Context(), wire.ConditionRequest{
			Agent: conformanceAgent, Path: path, Context: refundContext(140),
		})
		expectNoError(t, err)
		same(t, "result", got.Result, want)
	}
}

func (c conformance) executeOrder(t *testing.T) {
	got, err := c.client.Execute(t.Context(), wire.ExecuteRequest{
		Agent: conformanceAgent, Path: orderPath, Input: map[string]any{orderField: orderA1001},
		Context: refundContext(140), Attempt: 1,
	})
	expectNoError(t, err)
	same(t, "output", got.Output, orderOutput())
	same(t, "untrusted", got.Untrusted, false)
	same(t, "no preview", got.Preview, "")
}

func (c conformance) executePreview(t *testing.T) {
	got, err := c.client.Execute(t.Context(), wire.ExecuteRequest{
		Agent: conformanceAgent, Path: "refundIssued", Context: issuedContext(), Attempt: 1,
	})
	expectNoError(t, err)
	same(t, "preview", got.Preview, "Order A-1001: refunded 120 EUR")
	same(t, "no output", got.Output, nil)
}

func (c conformance) unknownPath(t *testing.T) {
	_, err := c.client.Map(t.Context(), wire.MapRequest{
		Agent: conformanceAgent, Path: "nowhere", Context: refundContext(140),
	})
	expectStated(t, err, unknownSentence, false)
}

func (c conformance) fakeType(t *testing.T) {
	got, err := c.client.Fake(t.Context(), wire.FakeRequest{
		Agent: conformanceAgent, Path: typeField, Step: "classify-ticket",
		Input: map[string]any{"subject": "s", "body": "b"},
	})
	expectNoError(t, err)
	same(t, "output", got.Output, map[string]any{typeField: stepPath})
	same(t, "cost", got.Cost, map[string]any{})
}

func (c conformance) output(path string, context, want map[string]any) func(t *testing.T) {
	return func(t *testing.T) {
		got, err := c.client.Output(t.Context(), wire.OutputRequest{Agent: conformanceAgent, Path: path, Context: context})
		expectNoError(t, err)
		same(t, "output", got.Output, want)
	}
}

func (c conformance) reconcile(t *testing.T) {
	got, err := c.client.Reconcile(t.Context(), wire.ReconcileRequest{
		Agent: conformanceAgent, Path: stepPath, OperationID: "op-none",
	})
	expectNoError(t, err)
	same(t, "outcome", got.Outcome, "unknown")
	same(t, "no output", got.Output, nil)
}

// TestConformanceTable holds the literals of the wire, one row per answer. test/worker-parity.test.ts runs it against
// the real worker and counts its subtests and requests.
func TestConformanceTable(t *testing.T) {
	c := conformance{client: conformanceTarget(t)}
	t.Run("health", c.health)
	t.Run("map on lookups.order", c.mapOrder)
	t.Run("condition true on largeRefund", c.condition("largeRefund", true))
	t.Run("condition false on fourEyes", c.condition("fourEyes", false))
	t.Run("execute on lookups.order", c.executeOrder)
	t.Run("execute on refundIssued gives a preview", c.executePreview)
	t.Run("a stated failure on an unknown path", c.unknownPath)
	t.Run("fake on type", c.fakeType)
	t.Run("output of the top agent", c.output("", topContext(), topOutput()))
	t.Run("output of fraud", c.output("fraud", fraudContext(), fraudOutput()))
	t.Run("reconcile on refund", c.reconcile)
}

func expectNoError(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("got %v", err)
	}
}
