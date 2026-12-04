package telemetry_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/telemetry"
)

func failingRun() []events.Event {
	step := stepTrace()
	nested := &events.Trace{TraceID: traceID, SpanID: "1111111111111111"}
	return []events.Event{
		{Type: events.TypeRunStarted, Timestamp: at(0)},
		{Type: events.TypeStepStarted, Timestamp: at(1)},
		{Type: events.TypeStepFinished, Timestamp: at(1)},
		{Type: events.TypeStepFinished, Timestamp: at(1), Trace: nested},
		{Type: events.TypeStepStarted, Timestamp: at(1), Trace: nested, Step: ref()},
		{Type: events.TypeStepStarted, Timestamp: at(1), Trace: step, Step: ref()},
		{
			Type: events.TypeCustom, Timestamp: at(2), Name: events.NameModelAttempt, Seq: 3,
			Value: map[string]any{"modelId": "bare", outcomeKey: "refused", "attempt": 2.0},
		},
		{
			Type: events.TypeCustom, Timestamp: at(3), Trace: step, Name: events.NameConnectorCalled, Seq: 4,
			Value: map[string]any{"tool": agentName, outcomeKey: "failed"},
		},
		{
			Type: events.TypeCustom, Timestamp: at(4), Trace: step, Name: events.NameApprovalRequested, Seq: 5,
			Value: map[string]any{approvalKey: approvalOne},
		},
		{
			Type: events.TypeCustom, Timestamp: at(5), Name: events.NameApprovalExpired,
			Value: map[string]any{approvalKey: approvalOne},
		},
		{
			Type: events.TypeCustom, Timestamp: at(5), Name: events.NameApprovalAnswered,
			Value: map[string]any{approvalKey: "ap_unknown"},
		},
		{Type: events.TypeStepFinished, Timestamp: at(6), Trace: step, Status: events.StatusFailed, Code: "step-failed"},
		{Type: events.TypeRunFinished, Timestamp: at(7), Outcome: events.OutcomeFailed},
	}
}

func TestFailedStepsModelsAndToolsAreErrorSpansWithCodesOnly(t *testing.T) {
	run := store.Run{ID: runID, Agent: agentName, TraceID: traceID, RootSpan: rootSpan, Created: at(0).Time}
	spans := telemetry.Spans(run, failingRun(), false)
	failed := 0
	for _, span := range spans {
		if span.Failed {
			failed++
		}
	}
	if failed != 4 {
		t.Fatalf("want the run, the step, the model and the tool failed, got %d of %+v", failed, spans)
	}
	body, err := telemetry.Encode(append(spans, telemetry.Span{Attrs: []telemetry.Attr{
		{Key: "n", Value: 1}, {Key: "b", Value: true}, {Key: "f", Value: 0.5}, {Key: "x", Value: []int{1}},
	}}))
	if err != nil || !json.Valid(body) || !strings.Contains(string(body), `"intValue":"1"`) {
		t.Fatalf("encoded %s, %v", body, err)
	}
}

type broken struct{}

func (broken) RoundTrip(*http.Request) (*http.Response, error) { return nil, errors.New("down") }

func TestAnUnreachableOrRedirectingCollectorOrAFinal4xxIsDroppedWithOneLine(t *testing.T) {
	cases := map[string]http.RoundTripper{
		"redirect": &collector{answers: []reply{answer(302, map[string]string{"Location": "https://y.test/"}, "")}},
		"final":    &collector{answers: []reply{answer(400, map[string]string{retryHeader: "soon"}, "")}},
		"partial":  &collector{answers: []reply{answer(200, nil, `{"partialSuccess":{}}`)}},
	}
	for name, network := range cases {
		logger, logs := logged()
		e := telemetry.Wrap(newMemory(), telemetry.Collector{Connection: connectionName, URL: collectorURL, Network: network},
			logger)
		seeded(t, e, runID, false)
		_ = e.Close()
		if strings.Count(logs.String(), "\n") > 1 || strings.Contains(logs.String(), "x.test") {
			t.Errorf("%s: logs %s", name, logs)
		}
	}
}

func TestABrokenCollectorNeverHoldsTheStopPastItsBound(t *testing.T) {
	synctest.Test(t, stopsOnTime)
}

func stopsOnTime(t *testing.T) {
	logger, _ := logged()
	e := telemetry.Wrap(newMemory(), telemetry.Collector{Connection: connectionName, URL: "::", Network: broken{}}, logger)
	seeded(t, e, runID, false)
	if _, err := e.AppendEvent("run_missing", events.Event{Type: events.TypeRunError}); err != nil {
		t.Logf("a missing run: %v", err)
	}
	start := time.Now()
	_ = e.Close()
	if time.Since(start) > 3*time.Second {
		t.Fatal("the stop waited on a broken collector")
	}
	if _, err := e.AppendEvent(runID, events.Event{Type: events.TypeRunFinished}); err == nil {
		t.Log("an event after the stop is kept by the store and not exported")
	}
}

// lines is a log the worker writes to and the test reads, under one lock.
type lines struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (l *lines) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buffer.Write(p)
}

func (l *lines) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buffer.String()
}

// TestAC1204FiveTracesQueuedForAnUnreachableCollectorAreAllDroppedWithinTheWindow retries the first trace for
// 1+2+4+8 s on the synctest clock; the four behind it are then dropped at once, not 15 s each.
//
// @obligation AC-1204
func TestAC1204FiveTracesQueuedForAnUnreachableCollectorAreAllDroppedWithinTheWindow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		log := &lines{}
		e := telemetry.Wrap(newMemory(), telemetry.Collector{
			Connection: connectionName, URL: collectorURL, Network: broken{},
		}, slog.New(slog.NewJSONHandler(log, nil)))
		start := time.Now()
		for n := range 5 {
			seeded(t, e, fmt.Sprintf("run_%d", n), false)
		}
		time.Sleep(16 * time.Second)
		synctest.Wait()
		said := log.String()
		if got := strings.Count(said, `"msg":"trace export dropped a trace"`); got != 5 {
			t.Fatalf("after %v the log has %d dropped lines, want 5 within 60 s: %s", time.Since(start), got, said)
		}
		if strings.Count(said, `"reason":"unreachable"`) != 5 || strings.Count(said, `"connection":"traces"`) != 5 ||
			strings.Contains(said, "x.test") || strings.Contains(said, "http") {
			t.Fatalf("each line must name the connection and reason=unreachable and no address: %s", said)
		}
		_ = e.Close()
	})
}
