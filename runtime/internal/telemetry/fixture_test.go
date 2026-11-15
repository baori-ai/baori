package telemetry_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

const (
	agentName      = "refund"
	commentCanary  = "CANARY-comment"
	personalCanary = "CANARY-personal@example.com"
	approvalKey    = "approvalId"
	outcomeKey     = "outcome"
	approvalOne    = "ap_1"
	retryHeader    = "Retry-After"
	collectorURL   = "https://x.test"
	connectionName = "traces"
	answerCanary   = "CANARY-answer"
	errorCanary    = "CANARY-error-text"
	runID          = "run_1"
	traceID        = "0af7651916cd43dd8448eb211c80319c"
	rootSpan       = "b7ad6b7169203331"
	stepSpan       = "00f067aa0ba902b7"
	canaryKey      = "sk-CANARY-key-0001"
)

func canaries() []string {
	return []string{
		"CANARY-prompt", answerCanary, "CANARY-tool-args", "CANARY-tool-result", commentCanary,
		"CANARY-subject-42", personalCanary, canaryKey, errorCanary,
	}
}

func at(second int) events.Stamp {
	return events.Stamp{Time: time.Date(2026, 11, 15, 10, 0, second, 0, time.UTC)}
}

func stepTrace() *events.Trace {
	return &events.Trace{TraceID: traceID, SpanID: stepSpan, ParentSpanID: rootSpan}
}

func ref() *events.StepRef {
	return &events.StepRef{ID: "reply", Path: "reply", Kind: "ai", Title: "CANARY-prompt title"}
}

func startedEvent() events.Event {
	return events.Event{Type: events.TypeRunStarted, Timestamp: at(0), Agent: agentName, Input: map[string]any{
		"subject": "CANARY-subject-42", "email": personalCanary, "prompt": "CANARY-prompt",
	}}
}

func runEvents() []events.Event {
	step := stepTrace()
	return []events.Event{
		startedEvent(),
		{Type: events.TypeStepStarted, Timestamp: at(1), Trace: step, Step: ref(), Input: "CANARY-tool-args"},
		{
			Type: events.TypeCustom, Timestamp: at(3), Trace: step, Seq: 3, Name: events.NameModelAttempt,
			Value: map[string]any{
				"modelId": "compatible:mistral-small-2506", outcomeKey: "answered", "attempt": 1, "estimate": false,
				"connection": "mistral", "reason": "CANARY-answer " + canaryKey, "cost": &events.Cost{
					Money: &plan.Money{Amount: 0.002, Currency: "USD"}, TokensIn: 88, TokensOut: 7,
				},
			},
		},
		{
			Type: events.TypeCustom, Timestamp: at(4), Trace: step, Seq: 4, Name: events.NameConnectorCalled,
			Value: map[string]any{
				"tool": agentName, outcomeKey: "executed", "access": "write", "connection": "stripe",
				"result": "CANARY-tool-result",
			},
		},
		{
			Type: events.TypeCustom, Timestamp: at(5), Trace: step, Seq: 5, Name: events.NameApprovalRequested,
			Value: map[string]any{approvalKey: approvalOne, "shows": map[string]any{"note": commentCanary}},
		},
		{
			Type: events.TypeCustom, Timestamp: at(9), Trace: step, Seq: 6, Name: events.NameApprovalAnswered,
			Value: map[string]any{
				approvalKey: approvalOne, "decision": "approve", "comment": commentCanary,
				"by": personalCanary,
			},
		},
		{
			Type: events.TypeStepFinished, Timestamp: at(10), Trace: step, Step: ref(), Status: events.StatusDone,
			Output: answerCanary, Error: errorCanary,
		},
		{
			Type: events.TypeRunFinished, Timestamp: at(11), Outcome: events.OutcomeCompleted,
			Result: answerCanary, Message: errorCanary,
		},
	}
}

func seeded(t *testing.T, s store.Store, id string, capture bool) {
	t.Helper()
	data, _ := json.Marshal(map[string]any{"agent": agentName, "captureContent": capture})
	run := store.Run{
		ID: id, Agent: agentName, Mode: "live", Status: "running", Plan: data, TraceID: traceID, RootSpan: rootSpan,
		Created: at(0).Time,
	}
	if err := s.CreateRun(run); err != nil {
		t.Fatal(err)
	}
	for _, event := range runEvents() {
		event.RunID = id
		if _, err := s.AppendEvent(id, event); err != nil {
			t.Fatal(err)
		}
	}
}

func newMemory() store.Store {
	return memory.New()
}

type collector struct {
	mu       sync.Mutex
	bodies   [][]byte
	headers  []http.Header
	answers  []reply
	answered int
}

func (c *collector) RoundTrip(request *http.Request) (*http.Response, error) {
	body, _ := io.ReadAll(request.Body)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.bodies = append(c.bodies, body)
	c.headers = append(c.headers, request.Header.Clone())
	given := reply{status: http.StatusOK, body: "{}"}
	if len(c.answers) > 0 {
		given = c.answers[min(c.answered, len(c.answers)-1)]
		c.answered++
	}
	held := http.Header{}
	for name, value := range given.header {
		held.Set(name, value)
	}
	return &http.Response{StatusCode: given.status, Header: held, Body: io.NopCloser(strings.NewReader(given.body))}, nil
}

func (c *collector) sent() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.bodies)
}

type reply struct {
	status int
	header map[string]string
	body   string
}

func answer(status int, header map[string]string, body string) reply {
	return reply{status: status, header: header, body: body}
}

func logged() (*slog.Logger, *bytes.Buffer) {
	var buffer bytes.Buffer
	return slog.New(slog.NewJSONHandler(&buffer, nil)), &buffer
}
