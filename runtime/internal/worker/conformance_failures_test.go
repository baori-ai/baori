package worker_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/worker"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	failuresAgent  = "failures"
	cancelledAfter = 200 * time.Millisecond
	shutSentence   = "Fails threw: the shop is shut"
	boolSentence   = "The condition of fails must give true or false, and it gave undefined."
	throwSentence  = "The code of failsWriting threw."
	outputSentence = "BadOutput returned an output its schema refuses: " +
		"said: Invalid input: expected string, received number"
	fakeSentence = "There is no AI.fake for NoFake. Register one in app/fakes."
)

// failureTargets are the workers the failure rows run against: a live one, one where one call's child ended and one
// that has stopped, each real when test/worker-parity.test.ts names it, else the stub scripted to the same answers.
type failureTargets struct {
	live, dead, stopped string
}

func failureScript() *workertest.Stub {
	stub := workertest.New()
	stub.On("fails", workertest.Script{
		Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			return wire.ExecuteResponse{}, &wire.CallError{Message: shutSentence, Retryable: true}
		},
		Condition: func(wire.ConditionRequest) (wire.ConditionResponse, error) {
			return wire.ConditionResponse{}, &wire.CallError{Message: boolSentence}
		},
	})
	stub.On("failsWriting", workertest.Script{
		Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			return wire.ExecuteResponse{}, &workertest.RawAnswer{Status: http.StatusInternalServerError}
		},
		Condition: func(wire.ConditionRequest) (wire.ConditionResponse, error) {
			return wire.ConditionResponse{}, &wire.CallError{Message: throwSentence}
		},
	})
	stub.On("badOutput", workertest.Script{
		Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			return wire.ExecuteResponse{}, &wire.CallError{Message: outputSentence}
		},
	})
	stub.On("noFake", workertest.Script{Fake: func(wire.FakeRequest) (wire.FakeResponse, error) {
		return wire.FakeResponse{}, &wire.CallError{Message: fakeSentence}
	}})
	stub.On("stalls", workertest.Script{
		Execute: func(ctx context.Context, _ wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			<-ctx.Done()
			return wire.ExecuteResponse{}, ctx.Err()
		},
	})
	return stub
}

func exitedChildScript() *workertest.Stub {
	stub := workertest.New()
	stub.On("exits", workertest.Script{
		Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			return wire.ExecuteResponse{}, &workertest.RawAnswer{Status: http.StatusInternalServerError}
		},
	})
	return stub
}

func endChild(t *testing.T, url string) {
	t.Helper()
	body := strings.NewReader(`{"agent":"failures","path":"exits","input":{},"context":{}}`)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, url+workertest.EndpointExecute, body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("got %d ending the child, want 500", resp.StatusCode)
	}
}

func stubTargets(t *testing.T) failureTargets {
	t.Helper()
	live := httptest.NewServer(failureScript().Handler())
	t.Cleanup(live.Close)
	dead := httptest.NewServer(exitedChildScript().Handler())
	t.Cleanup(dead.Close)
	endChild(t, dead.URL)
	stopped := httptest.NewServer(http.NotFoundHandler())
	stopped.Close()
	return failureTargets{live: live.URL, dead: dead.URL, stopped: stopped.URL}
}

func targetsOf(t *testing.T) failureTargets {
	t.Helper()
	if live := os.Getenv("BAORI_FAILURES_URL"); live != "" {
		return failureTargets{
			live: live, dead: os.Getenv("BAORI_DEAD_WORKER_URL"), stopped: os.Getenv("BAORI_STOPPED_WORKER_URL"),
		}
	}
	return stubTargets(t)
}

func expectStated(t *testing.T, err error, message string, retryable bool) {
	t.Helper()
	var stated *wire.CallError
	if !errors.As(err, &stated) {
		t.Fatalf("got %v, want a stated failure", err)
	}
	if stated.Message != message || stated.Retryable != retryable {
		t.Errorf("got %q retryable %v, want %q retryable %v", stated.Message, stated.Retryable, message, retryable)
	}
}

func expectNoUsableAnswer(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, wire.ErrNoAnswer) {
		t.Errorf("got %v, want no usable answer", err)
	}
}

func failuresContext() map[string]any {
	return map[string]any{"input": map[string]any{}}
}

// failureRows runs the failure rows against one live worker.
type failureRows struct {
	client *worker.Client
}

func (f failureRows) execute(t *testing.T, path string) error {
	t.Helper()
	_, err := f.client.Execute(t.Context(), wire.ExecuteRequest{
		Agent: failuresAgent, Path: path, Input: map[string]any{}, Context: failuresContext(), Attempt: 1,
	})
	return err
}

func (f failureRows) stated(path, message string, retryable bool) func(t *testing.T) {
	return func(t *testing.T) {
		expectStated(t, f.execute(t, path), message, retryable)
	}
}

func (f failureRows) condition(path, message string) func(t *testing.T) {
	return func(t *testing.T) {
		_, err := f.client.Condition(t.Context(), wire.ConditionRequest{
			Agent: failuresAgent, Path: path, Context: failuresContext(),
		})
		expectStated(t, err, message, false)
	}
}

func (f failureRows) noFake(t *testing.T) {
	_, err := f.client.Fake(t.Context(), wire.FakeRequest{
		Agent: failuresAgent, Path: "noFake", Step: "no-fake", Input: map[string]any{},
	})
	expectStated(t, err, fakeSentence, false)
}

func (f failureRows) cancelled(t *testing.T) {
	bounded, cancel := context.WithTimeout(t.Context(), cancelledAfter)
	defer cancel()
	_, err := f.client.Execute(bounded, wire.ExecuteRequest{
		Agent: failuresAgent, Path: "stalls", Input: map[string]any{}, Context: failuresContext(), Attempt: 1,
	})
	expectNoUsableAnswer(t, err)
}

// TestConformanceFailures classifies every way a call fails through the real Client.
func TestConformanceFailures(t *testing.T) {
	targets := targetsOf(t)
	f := failureRows{client: worker.New(targets.live)}
	t.Run("a read tool's throw is stated and retryable", f.stated("fails", shutSentence, true))
	t.Run("a write tool's throw is no usable answer", func(t *testing.T) {
		expectNoUsableAnswer(t, f.execute(t, "failsWriting"))
	})
	t.Run("a condition giving no boolean gives no result", f.condition("fails", boolSentence))
	t.Run("a condition that throws gives no result", f.condition("failsWriting", throwSentence))
	t.Run("invalid read output is stated and no try helps", f.stated("badOutput", outputSentence, false))
	t.Run("an AI step with no fake names the class", f.noFake)
	t.Run("health after a call's child ended stays ok, as the next call gets a fresh child", func(t *testing.T) {
		if err := worker.New(targets.dead).Health(t.Context()); err != nil {
			t.Errorf("got %v, want the worker healthy", err)
		}
	})
	t.Run("a stopped worker is unreachable and names its address", func(t *testing.T) {
		err := worker.New(targets.stopped).Health(t.Context())
		if !errors.Is(err, wire.ErrUnreachable) || !strings.Contains(err.Error(), targets.stopped) {
			t.Errorf("got %v, want unreachable naming %s", err, targets.stopped)
		}
	})
	t.Run("a cancelled call gives no answer", f.cancelled)
}
