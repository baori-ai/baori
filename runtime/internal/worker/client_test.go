package worker_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/worker"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	stepPath    = "refund"
	operationID = "op_1"
)

func serveStub(t *testing.T) (*worker.Client, *workertest.Stub) {
	t.Helper()
	stub := workertest.New()
	server := httptest.NewServer(stub.Handler())
	t.Cleanup(server.Close)
	return worker.New(server.URL), stub
}

func TestEachEndpointRoundTrips(t *testing.T) {
	client, stub := serveStub(t)
	ctx := context.Background()
	input := map[string]any{"orderId": "1042"}
	cost := &events.Cost{Money: &plan.Money{Amount: 0.1, Currency: "EUR"}}
	stub.On(stepPath, workertest.Script{
		Map: func(wire.MapRequest) (wire.MapResponse, error) {
			return wire.MapResponse{Input: input, Reads: []string{"order.id"}, ReadsPartial: true}, nil
		},
		Execute: func(_ context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			return wire.ExecuteResponse{Output: req.OperationID, Untrusted: true, Preview: "p"}, nil
		},
		Condition: func(wire.ConditionRequest) (wire.ConditionResponse, error) {
			return wire.ConditionResponse{Result: true}, nil
		},
		Output: func(wire.OutputRequest) (wire.OutputResponse, error) { return wire.OutputResponse{Output: "o"}, nil },
		Fake: func(wire.FakeRequest) (wire.FakeResponse, error) {
			return wire.FakeResponse{Output: "f", Cost: cost}, nil
		},
		Reconcile: func(wire.ReconcileRequest) (wire.ReconcileResponse, error) {
			return wire.ReconcileResponse{Outcome: "done"}, nil
		},
		Check: func(wire.CheckRequest) (wire.CheckResponse, error) {
			return wire.CheckResponse{Ready: true, Output: "c"}, nil
		},
	})
	checkMapAndExecute(ctx, t, client)
	checkRest(ctx, t, client, cost)
	calls := stub.CallsTo(workertest.EndpointExecute, stepPath)
	if len(calls) != 1 || calls[0].OperationID != operationID || calls[0].Attempt != 2 {
		t.Errorf("the stub recorded %+v, want operation op_1 attempt 2", calls)
	}
}

func checkMapAndExecute(ctx context.Context, t *testing.T, client *worker.Client) {
	t.Helper()
	mapped, err := client.Map(ctx, wire.MapRequest{Path: stepPath})
	if err != nil || mapped.Reads[0] != "order.id" || !mapped.ReadsPartial {
		t.Errorf("map: got %+v, %v", mapped, err)
	}
	done, err := client.Execute(ctx, wire.ExecuteRequest{Path: stepPath, OperationID: operationID, Attempt: 2})
	if err != nil || done.Output != operationID || !done.Untrusted || done.Preview != "p" {
		t.Errorf("execute: got %+v, %v", done, err)
	}
}

func checkRest(ctx context.Context, t *testing.T, client *worker.Client, cost *events.Cost) {
	t.Helper()
	cond, err := client.Condition(ctx, wire.ConditionRequest{Path: stepPath})
	if err != nil || !cond.Result {
		t.Errorf("condition: got %+v, %v", cond, err)
	}
	out, err := client.Output(ctx, wire.OutputRequest{Path: stepPath})
	if err != nil || out.Output != "o" {
		t.Errorf("output: got %+v, %v", out, err)
	}
	fake, err := client.Fake(ctx, wire.FakeRequest{Path: stepPath})
	if err != nil || fake.Output != "f" || fake.Cost.Money.Amount != cost.Money.Amount {
		t.Errorf("fake: got %+v, %v", fake, err)
	}
	rec, err := client.Reconcile(ctx, wire.ReconcileRequest{Path: stepPath})
	if err != nil || rec.Outcome != "done" {
		t.Errorf("reconcile: got %+v, %v", rec, err)
	}
	checkCheck(ctx, t, client)
}

func checkCheck(ctx context.Context, t *testing.T, client *worker.Client) {
	t.Helper()
	checked, err := client.Check(ctx, wire.CheckRequest{Path: stepPath})
	if err != nil || !checked.Ready || checked.Output != "c" {
		t.Errorf("check: got %+v, %v", checked, err)
	}
}

func failing(failure error) workertest.Script {
	return workertest.Script{
		Map: func(wire.MapRequest) (wire.MapResponse, error) { return wire.MapResponse{}, failure },
	}
}

func TestFailuresAreClassified(t *testing.T) {
	cases := []struct {
		name        string
		failure     error
		noAnswer    bool
		unreachable bool
		retryable   bool
	}{
		{"worker error, retryable", &wire.CallError{Message: "m", Retryable: true}, false, false, true},
		{"worker error, final", &wire.CallError{Message: "m"}, false, false, false},
		{"500 without a message", &workertest.RawAnswer{Status: 500, Body: "oops"}, true, false, true},
		{"not JSON", &workertest.RawAnswer{Status: 200, Body: "<html>"}, true, false, true},
		{"wrong shape", &workertest.RawAnswer{Status: 200, Body: `{"input":1,"reads":"x"}`}, true, false, true},
		{"404 without a message", &workertest.RawAnswer{Status: 404, Body: "gone"}, false, false, false},
		{"dropped connection", wire.ErrNoAnswer, true, true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client, stub := serveStub(t)
			stub.On(stepPath, failing(tc.failure))
			_, err := client.Map(context.Background(), wire.MapRequest{Path: stepPath})
			if err == nil {
				t.Fatalf("got no error")
			}
			if got := errors.Is(err, wire.ErrNoAnswer); got != tc.noAnswer {
				t.Errorf("no answer: got %v, want %v (%v)", got, tc.noAnswer, err)
			}
			if got := errors.Is(err, wire.ErrUnreachable); got != tc.unreachable {
				t.Errorf("unreachable: got %v, want %v (%v)", got, tc.unreachable, err)
			}
			if got := wire.Retryable(err); got != tc.retryable {
				t.Errorf("retryable: got %v, want %v (%v)", got, tc.retryable, err)
			}
		})
	}
}

func TestAWorkerThatIsGoneIsUnreachableAndNamesItsAddress(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	address := server.URL
	server.Close()
	_, err := worker.New(address).Map(context.Background(), wire.MapRequest{})
	if !errors.Is(err, wire.ErrUnreachable) {
		t.Fatalf("got %v, want ErrUnreachable", err)
	}
	if !strings.Contains(err.Error(), address) {
		t.Errorf("got %q, want it to name %s", err, address)
	}
}

func TestACancelledContextEndsTheCallWithNoAnswer(t *testing.T) {
	client, stub := serveStub(t)
	entered := make(chan struct{})
	stub.On(stepPath, workertest.Script{
		Execute: func(ctx context.Context, _ wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			close(entered)
			<-ctx.Done()
			return wire.ExecuteResponse{}, wire.ErrNoAnswer
		},
	})
	ctx, cancel := context.WithCancel(context.Background())
	var owner sync.WaitGroup
	defer owner.Wait()
	owner.Go(func() {
		<-entered
		cancel()
	})
	_, err := client.Execute(ctx, wire.ExecuteRequest{Path: stepPath})
	if !errors.Is(err, wire.ErrNoAnswer) {
		t.Errorf("got %v, want ErrNoAnswer", err)
	}
}

func TestHealth(t *testing.T) {
	client, _ := serveStub(t)
	if err := client.Health(context.Background()); err != nil {
		t.Errorf("a healthy worker: got %v", err)
	}
	down := httptest.NewServer(http.NotFoundHandler())
	defer down.Close()
	if err := worker.New(down.URL).Health(context.Background()); err == nil {
		t.Errorf("a worker answering 404: got no error")
	}
	address := down.URL
	down.Close()
	if err := worker.New(address).Health(context.Background()); !errors.Is(err, wire.ErrUnreachable) {
		t.Errorf("a worker that is gone: got %v, want ErrUnreachable", err)
	}
	if err := worker.New("http://%zz").Health(context.Background()); err == nil {
		t.Errorf("a bad address: got no error")
	}
}

func TestRequestsThatCannotBeSentAreReported(t *testing.T) {
	ctx := context.Background()
	client, _ := serveStub(t)
	if _, err := client.Map(ctx, wire.MapRequest{Context: map[string]any{"x": make(chan int)}}); err == nil {
		t.Errorf("a request that cannot be encoded: got no error")
	}
	if _, err := worker.New("http://%zz").Map(ctx, wire.MapRequest{}); err == nil {
		t.Errorf("a bad address: got no error")
	}
}

func TestAnAnswerCutOffHalfWayIsNoAnswer(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		_, _ = w.Write([]byte("{"))
	}))
	defer server.Close()
	_, err := worker.New(server.URL).Map(context.Background(), wire.MapRequest{})
	if !errors.Is(err, wire.ErrNoAnswer) {
		t.Errorf("got %v, want ErrNoAnswer", err)
	}
}

// @obligation AC-39
func TestConditionWithoutABooleanResultIsAnError(t *testing.T) {
	bodies := []string{`{}`, `{"result":null}`, `{"value":true}`, `null`, `{"result":"true"}`, `{"result":1}`, `[]`}
	for _, body := range bodies {
		t.Run(body, func(t *testing.T) {
			client, stub := serveStub(t)
			stub.On(stepPath, workertest.Script{
				Condition: func(wire.ConditionRequest) (wire.ConditionResponse, error) {
					return wire.ConditionResponse{}, &workertest.RawAnswer{Status: http.StatusOK, Body: body}
				},
			})
			_, err := client.Condition(context.Background(), wire.ConditionRequest{Path: stepPath})
			if !errors.Is(err, wire.ErrNoAnswer) {
				t.Errorf("got %v, want no usable answer", err)
			}
		})
	}
}

func TestConditionReadsAPresentFalseAndTrue(t *testing.T) {
	for body, want := range map[string]bool{`{"result":false}`: false, `{"result":true}`: true} {
		t.Run(body, func(t *testing.T) {
			client, stub := serveStub(t)
			stub.On(stepPath, workertest.Script{
				Condition: func(wire.ConditionRequest) (wire.ConditionResponse, error) {
					return wire.ConditionResponse{}, &workertest.RawAnswer{Status: http.StatusOK, Body: body}
				},
			})
			got, err := client.Condition(context.Background(), wire.ConditionRequest{Path: stepPath})
			if err != nil || got.Result != want {
				t.Errorf("got %v, %v, want %v", got, err, want)
			}
		})
	}
}

// @obligation AC-39
func TestANullBodyIsNoAnswerOnEveryEndpoint(t *testing.T) {
	client, stub := serveStub(t)
	raw := &workertest.RawAnswer{Status: http.StatusOK, Body: `null`}
	stub.On(stepPath, workertest.Script{
		Map: func(wire.MapRequest) (wire.MapResponse, error) { return wire.MapResponse{}, raw },
		Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			return wire.ExecuteResponse{}, raw
		},
		Output:    func(wire.OutputRequest) (wire.OutputResponse, error) { return wire.OutputResponse{}, raw },
		Fake:      func(wire.FakeRequest) (wire.FakeResponse, error) { return wire.FakeResponse{}, raw },
		Reconcile: func(wire.ReconcileRequest) (wire.ReconcileResponse, error) { return wire.ReconcileResponse{}, raw },
	})
	ctx := context.Background()
	calls := map[string]func() error{
		"map": func() error { _, err := client.Map(ctx, wire.MapRequest{Path: stepPath}); return err },
		"execute": func() error {
			_, err := client.Execute(ctx, wire.ExecuteRequest{Path: stepPath})
			return err
		},
		"output": func() error { _, err := client.Output(ctx, wire.OutputRequest{Path: stepPath}); return err },
		"fake":   func() error { _, err := client.Fake(ctx, wire.FakeRequest{Path: stepPath}); return err },
		"reconcile": func() error {
			_, err := client.Reconcile(ctx, wire.ReconcileRequest{Path: stepPath})
			return err
		},
	}
	for name, send := range calls {
		if err := send(); !errors.Is(err, wire.ErrNoAnswer) {
			t.Errorf("%s: got %v, want no usable answer", name, err)
		}
	}
}

func conditionAnswering(t *testing.T, body string) (wire.ConditionResponse, error) {
	t.Helper()
	client, stub := serveStub(t)
	stub.On(stepPath, workertest.Script{
		Condition: func(wire.ConditionRequest) (wire.ConditionResponse, error) {
			return wire.ConditionResponse{}, &workertest.RawAnswer{Status: http.StatusOK, Body: body}
		},
	})
	return client.Condition(context.Background(), wire.ConditionRequest{Path: stepPath})
}

// @obligation AC-41
func TestConditionTakesNoResultFromACaseVariantKey(t *testing.T) {
	bodies := []string{
		`{"RESULT":false}`, `{"Result":false}`, `{"RESULT":true}`, `{"rESULT":false}`, `{"result":null,"RESULT":false}`,
		`{"RESULT":false,"result":null}`, `{"result":"false","RESULT":false}`,
		`{"result":true,"RESULT":false}`, `{"RESULT":false,"result":true}`, `{"result":false,"RESULT":true}`,
	}
	for _, body := range bodies {
		t.Run(body, func(t *testing.T) {
			if got, err := conditionAnswering(t, body); !errors.Is(err, wire.ErrNoAnswer) {
				t.Errorf("got %v, %v, want no usable answer", got, err)
			}
		})
	}
}

// @obligation AC-41
func TestConditionReadsTheExactKeyWhateverIsBesideIt(t *testing.T) {
	bodies := map[string]bool{
		`{"result":false,"result":true}`:  true,
		`{"result":true,"result":false}`:  false,
		`{"result":true,"value":"other"}`: true,
	}
	for body, want := range bodies {
		t.Run(body, func(t *testing.T) {
			got, err := conditionAnswering(t, body)
			if err != nil || got.Result != want {
				t.Errorf("got %v, %v, want %v", got, err, want)
			}
		})
	}
}

// @obligation AC-41
func TestTheLastOfASameKeyDuplicateDecidesEvenWhenItIsNoBoolean(t *testing.T) {
	if got, err := conditionAnswering(t, `{"result":false,"result":null}`); !errors.Is(err, wire.ErrNoAnswer) {
		t.Errorf("got %v, %v, want no usable answer", got, err)
	}
}
