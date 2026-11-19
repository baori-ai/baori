package workertest_test

import (
	"bufio"
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const stepPath = "p"

func everyEndpoint(s *workertest.Stub) map[string]func() error {
	ctx := context.Background()
	return map[string]func() error{
		workertest.EndpointMap: func() error {
			_, err := s.Map(ctx, wire.MapRequest{Path: stepPath})
			return err
		},
		workertest.EndpointExecute: func() error {
			_, err := s.Execute(ctx, wire.ExecuteRequest{Path: stepPath})
			return err
		},
		workertest.EndpointCondition: func() error {
			_, err := s.Condition(ctx, wire.ConditionRequest{Path: stepPath})
			return err
		},
		workertest.EndpointOutput: func() error {
			_, err := s.Output(ctx, wire.OutputRequest{Path: stepPath})
			return err
		},
		workertest.EndpointFake: func() error {
			_, err := s.Fake(ctx, wire.FakeRequest{Path: stepPath})
			return err
		},
		workertest.EndpointReconcile: func() error {
			_, err := s.Reconcile(ctx, wire.ReconcileRequest{Path: stepPath})
			return err
		},
	}
}

func TestDefaultsAnswerEveryEndpointAndRecordTheCall(t *testing.T) {
	s := workertest.New()
	for endpoint, call := range everyEndpoint(s) {
		t.Run(endpoint, func(t *testing.T) {
			if err := call(); err != nil {
				t.Fatalf("call: %v", err)
			}
			if got := s.CallsTo(endpoint, stepPath); len(got) != 1 || len(got[0].Raw) == 0 {
				t.Errorf("got %+v, want one recorded call with its request", got)
			}
		})
	}
}

func TestScriptsAnswerTheirPath(t *testing.T) {
	boom := errors.New("boom")
	s := workertest.New()
	s.On(stepPath, workertest.Script{
		Map: func(wire.MapRequest) (wire.MapResponse, error) { return wire.MapResponse{}, boom },
		Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			return wire.ExecuteResponse{}, boom
		},
		Condition: func(wire.ConditionRequest) (wire.ConditionResponse, error) {
			return wire.ConditionResponse{}, boom
		},
		Output: func(wire.OutputRequest) (wire.OutputResponse, error) { return wire.OutputResponse{}, boom },
		Fake:   func(wire.FakeRequest) (wire.FakeResponse, error) { return wire.FakeResponse{}, boom },
		Reconcile: func(wire.ReconcileRequest) (wire.ReconcileResponse, error) {
			return wire.ReconcileResponse{}, boom
		},
	})
	for endpoint, call := range everyEndpoint(s) {
		t.Run(endpoint, func(t *testing.T) {
			if err := call(); !errors.Is(err, boom) {
				t.Errorf("got %v, want the script's error", err)
			}
		})
	}
}

func post(t *testing.T, handler http.Handler, w http.ResponseWriter, body string) {
	t.Helper()
	ctx := context.Background()
	r := httptest.NewRequestWithContext(ctx, http.MethodPost, workertest.EndpointMap, strings.NewReader(body))
	handler.ServeHTTP(w, r)
}

func mapFailing(failure error) *workertest.Stub {
	s := workertest.New()
	s.On(stepPath, workertest.Script{
		Map: func(wire.MapRequest) (wire.MapResponse, error) { return wire.MapResponse{}, failure },
	})
	return s
}

func TestHandlerWritesWhatTheScriptAnswers(t *testing.T) {
	cases := []struct {
		name    string
		failure error
		status  int
		body    string
	}{
		{"worker error", &wire.CallError{Message: "busy", Retryable: true}, http.StatusOK, `"retryable":true`},
		{"raw answer", &workertest.RawAnswer{Status: http.StatusTeapot, Body: "tea"}, http.StatusTeapot, "tea"},
		{"no answer without a hijack", wire.ErrNoAnswer, http.StatusBadGateway, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			post(t, mapFailing(tc.failure).Handler(), w, `{"path":"p"}`)
			if w.Code != tc.status {
				t.Errorf("status: got %d, want %d", w.Code, tc.status)
			}
			if !strings.Contains(w.Body.String(), tc.body) {
				t.Errorf("body: got %q, want it to contain %q", w.Body, tc.body)
			}
		})
	}
}

func TestHandlerAnswersASuccessAsJSON(t *testing.T) {
	w := httptest.NewRecorder()
	post(t, workertest.New().Handler(), w, `{"path":"p"}`)
	if got := w.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("got %q, want JSON", got)
	}
}

func TestHandlerRefusesABodyThatIsNotJSON(t *testing.T) {
	w := httptest.NewRecorder()
	post(t, workertest.New().Handler(), w, "{")
	if w.Code != http.StatusBadRequest {
		t.Errorf("got %d, want 400", w.Code)
	}
}

type brokenHijacker struct {
	http.ResponseWriter
}

func (brokenHijacker) Hijack() (conn net.Conn, rw *bufio.ReadWriter, err error) {
	return nil, nil, errors.New("no")
}

func TestAHijackThatFailsAnswersBadGateway(t *testing.T) {
	w := httptest.NewRecorder()
	post(t, mapFailing(wire.ErrNoAnswer).Handler(), brokenHijacker{w}, `{"path":"p"}`)
	if w.Code != http.StatusBadGateway {
		t.Errorf("got %d, want 502", w.Code)
	}
}

func TestANoAnswerDropsTheConnection(t *testing.T) {
	server := httptest.NewServer(mapFailing(wire.ErrNoAnswer).Handler())
	defer server.Close()
	ctx := context.Background()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL+workertest.EndpointMap,
		strings.NewReader(`{"path":"p"}`))
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	resp, err := server.Client().Do(req)
	if err == nil {
		_ = resp.Body.Close()
		t.Errorf("got status %d, want a dropped connection", resp.StatusCode)
	}
}

func TestHealthAnswers(t *testing.T) {
	ctx := context.Background()
	w := httptest.NewRecorder()
	r := httptest.NewRequestWithContext(ctx, http.MethodGet, "/health", http.NoBody)
	workertest.New().Handler().ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Errorf("got %d, want 200", w.Code)
	}
}

func TestARawAnswerNamesItself(t *testing.T) {
	raw := &workertest.RawAnswer{Status: 500, Body: "oops"}
	if !strings.Contains(raw.Error(), "oops") {
		t.Errorf("got %q, want it to name the body", raw.Error())
	}
}

func TestARequestThatCannotBeEncodedIsStillRecorded(t *testing.T) {
	s := workertest.New()
	req := wire.MapRequest{Path: stepPath, Context: map[string]any{"x": make(chan int)}}
	if _, err := s.Map(context.Background(), req); err != nil {
		t.Fatalf("map: %v", err)
	}
	if got := s.CallsTo(workertest.EndpointMap, stepPath); len(got) != 1 {
		t.Errorf("got %d calls, want 1", len(got))
	}
}

func TestACheckIsNotReadyUntilItsScriptSaysSoAndAReportIsRecorded(t *testing.T) {
	ctx := context.Background()
	s := workertest.New()
	if got, err := s.Check(ctx, wire.CheckRequest{Path: stepPath}); err != nil || got.Ready {
		t.Fatalf("an unscripted check gave %+v, %v", got, err)
	}
	s.On(stepPath, workertest.Script{
		Check: func(wire.CheckRequest) (wire.CheckResponse, error) { return wire.CheckResponse{Ready: true}, nil },
	})
	if got, err := s.Check(ctx, wire.CheckRequest{Path: stepPath}); err != nil || !got.Ready {
		t.Fatalf("a scripted check gave %+v, %v", got, err)
	}
	if _, err := s.Report(ctx, wire.ReportRequest{Path: stepPath, Verb: "remember"}); err != nil {
		t.Fatalf("report: %v", err)
	}
	checks, reports := s.CallsTo(workertest.EndpointCheck, stepPath), s.CallsTo(workertest.EndpointReport, stepPath)
	if len(checks) != 2 || len(reports) != 1 {
		t.Fatal("the checks and the report were not each recorded")
	}
}
