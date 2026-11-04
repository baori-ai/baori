package worker_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/worker"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	mapEndpoint       = "/map"
	executeEndpoint   = "/execute"
	conditionEndpoint = "/condition"
	outputEndpoint    = "/output"
	fakeEndpoint      = "/fake"
	reconcileEndpoint = "/reconcile"
)

// rawScript answers every endpoint with one status and body.
func rawScript(status int, body string) workertest.Script {
	raw := &workertest.RawAnswer{Status: status, Body: body}
	return workertest.Script{
		Map: func(wire.MapRequest) (wire.MapResponse, error) { return wire.MapResponse{}, raw },
		Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			return wire.ExecuteResponse{}, raw
		},
		Condition: func(wire.ConditionRequest) (wire.ConditionResponse, error) { return wire.ConditionResponse{}, raw },
		Output:    func(wire.OutputRequest) (wire.OutputResponse, error) { return wire.OutputResponse{}, raw },
		Fake:      func(wire.FakeRequest) (wire.FakeResponse, error) { return wire.FakeResponse{}, raw },
		Reconcile: func(wire.ReconcileRequest) (wire.ReconcileResponse, error) { return wire.ReconcileResponse{}, raw },
	}
}

// endpoints calls each endpoint of the client by its path.
func endpoints(client *worker.Client) map[string]func() error {
	ctx := context.Background()
	return map[string]func() error{
		mapEndpoint: func() error { _, err := client.Map(ctx, wire.MapRequest{Path: stepPath}); return err },
		executeEndpoint: func() error {
			_, err := client.Execute(ctx, wire.ExecuteRequest{Path: stepPath})
			return err
		},
		conditionEndpoint: func() error {
			_, err := client.Condition(ctx, wire.ConditionRequest{Path: stepPath})
			return err
		},
		outputEndpoint: func() error { _, err := client.Output(ctx, wire.OutputRequest{Path: stepPath}); return err },
		fakeEndpoint:   func() error { _, err := client.Fake(ctx, wire.FakeRequest{Path: stepPath}); return err },
		reconcileEndpoint: func() error {
			_, err := client.Reconcile(ctx, wire.ReconcileRequest{Path: stepPath})
			return err
		},
	}
}

func callEndpoint(t *testing.T, endpoint string, status int, body string) error {
	t.Helper()
	client, stub := serveStub(t)
	stub.On(stepPath, rawScript(status, body))
	return endpoints(client)[endpoint]()
}

// @obligation AC-44
func TestAKeyThatDiffersOnlyByCaseIsNoUsableAnswer(t *testing.T) {
	bodies := map[string][]string{
		executeEndpoint: {
			`{"output":{"ok":true},"ERROR":{"message":"x"}}`,
			`{"ERROR":{"message":"x"}}`,
			`{"error":{"message":"x","RETRYABLE":true}}`,
			`{"error":{"message":"x","retryable":false,"Retryable":true}}`,
			`{"error":{"MESSAGE":"x"}}`,
			`{"OUTPUT":{"ok":true}}`,
			`{"output":1,"Untrusted":true}`,
			`{"output":1,"cost":{"MONEY":{"amount":1,"currency":"EUR"}}}`,
			`{"output":1,"cost":{"money":{"AMOUNT":1,"currency":"EUR"}}}`,
			`{"output":1,"cost":5}`,
		},
		mapEndpoint: {`{"input":{"a":1},"INPUT":{"a":2}}`, `{"INPUT":{"a":2}}`, `{"input":1,"READS":["a"]}`},
		conditionEndpoint: {
			`{"RESULT":false}`, `{"result":true,"RESULT":false}`, `{"reſult":false}`, `{"result":true,"ERROR":{}}`,
		},
		outputEndpoint:    {`{"Output":1}`},
		fakeEndpoint:      {`{"output":1,"COST":{}}`},
		reconcileEndpoint: {`{"OUTCOME":"done"}`, `{"outcome":"failed","Outcome":"done"}`},
	}
	for endpoint, list := range bodies {
		for _, body := range list {
			t.Run(endpoint+" "+body, func(t *testing.T) {
				if err := callEndpoint(t, endpoint, http.StatusOK, body); !errors.Is(err, wire.ErrNoAnswer) {
					t.Errorf("got %v, want no usable answer", err)
				}
			})
		}
	}
}

// @obligation AC-44
func TestACaseVariantErrorIsNoStatedFailureAtAnyStatus(t *testing.T) {
	for _, status := range []int{http.StatusBadRequest, http.StatusInternalServerError} {
		err := callEndpoint(t, executeEndpoint, status, `{"ERROR":{"message":"x"}}`)
		if !errors.Is(err, wire.ErrNoAnswer) {
			t.Errorf("status %d: got %v, want no usable answer", status, err)
		}
	}
}

// @obligation AC-44
func TestOtherUnknownKeysAndTheDataInsideAValueStayAllowed(t *testing.T) {
	cases := []struct{ endpoint, body string }{
		{executeEndpoint, `{"output":1,"extra":true,"Extra":2,"errors":[]}`},
		{executeEndpoint, `{"output":{"OK":1,"ok":2,"ERROR":{"message":"x"}}}`},
		{mapEndpoint, `{"input":{"AMOUNT":1,"amount":2}}`},
		{conditionEndpoint, `{"result":true,"value":"other"}`},
		{fakeEndpoint, `{"output":1,"cost":{"money":{"amount":1,"currency":"EUR"},"note":"x"}}`},
	}
	for _, tc := range cases {
		t.Run(tc.endpoint+" "+tc.body, func(t *testing.T) {
			if err := callEndpoint(t, tc.endpoint, http.StatusOK, tc.body); err != nil {
				t.Errorf("got %v, want the answer read", err)
			}
		})
	}
}

// @obligation AC-44
func TestAStatedErrorIsReadFromTheLastOfASameKeyDuplicate(t *testing.T) {
	body := `{"error":{"RETRYABLE":true,"retryable":true},"error":{"message":"y"}}`
	err := callEndpoint(t, executeEndpoint, http.StatusOK, body)
	var stated *wire.CallError
	if !errors.As(err, &stated) || stated.Retryable || stated.Message != "y" {
		t.Errorf("got %v, want the last error alone, not retryable", err)
	}
}

func TestAnErrorOfTheWrongShapeIsStillNoStatedFailure(t *testing.T) {
	err := callEndpoint(t, executeEndpoint, http.StatusOK, `{"error":"boom"}`)
	if !errors.Is(err, wire.ErrNoAnswer) {
		t.Errorf("got %v, want no usable answer", err)
	}
}
