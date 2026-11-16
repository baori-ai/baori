package telemetry_test

import (
	"encoding/json"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/telemetry"
)

type trace struct {
	ResourceSpans []struct {
		SchemaURL  string `json:"schemaUrl"`
		ScopeSpans []struct {
			Spans []struct {
				TraceID string `json:"traceId"`
				SpanID  string `json:"spanId"`
				Parent  string `json:"parentSpanId"`
				Name    string `json:"name"`
				Start   string `json:"startTimeUnixNano"`
				End     string `json:"endTimeUnixNano"`
			} `json:"spans"`
		} `json:"scopeSpans"`
	} `json:"resourceSpans"`
}

func exported(t *testing.T, c *collector, capture bool) *telemetry.Exporter {
	t.Helper()
	logger, _ := logged()
	e := telemetry.Wrap(newMemory(), telemetry.Collector{
		Connection: connectionName, URL: "https://otlp.example.com/otel", Network: c,
		Headers: map[string]string{"Authorization": "Basic " + canaryKey},
	}, logger)
	seeded(t, e, runID, capture)
	return e
}

func TestAC10ARunThatEndsSendsOneTraceWithItsSpansInTheGenAIConventions(t *testing.T) {
	c := &collector{}
	e := exported(t, c, false)
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}
	if c.sent() != 1 {
		t.Fatalf("one trace per run, got %d", c.sent())
	}
	var got trace
	if err := json.Unmarshal(c.bodies[0], &got); err != nil {
		t.Fatal(err)
	}
	if got.ResourceSpans[0].SchemaURL != telemetry.SchemaURL {
		t.Fatalf("schema url %q", got.ResourceSpans[0].SchemaURL)
	}
	names := []string{}
	for _, span := range got.ResourceSpans[0].ScopeSpans[0].Spans {
		if span.TraceID != traceID {
			t.Errorf("span %s is in another trace %s", span.Name, span.TraceID)
		}
		names = append(names, span.Name)
	}
	want := "invoke_agent refund,baori.step reply,chat mistral-small-2506,execute_tool refund,baori.approval"
	if strings.Join(names, ",") != want {
		t.Fatalf("spans %v", names)
	}
}

func TestAC13ARefusingCollectorIsRetriedFourTimesThenDroppedAndTheRunStillEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := &collector{answers: []reply{answer(503, map[string]string{retryHeader: "7"}, "")}}
		logger, logs := logged()
		e := telemetry.Wrap(newMemory(), telemetry.Collector{Connection: connectionName, URL: collectorURL, Network: c},
			logger)
		started := time.Now()
		seeded(t, e, runID, false)
		if time.Since(started) != 0 {
			t.Fatal("the export delayed the run")
		}
		synctest.Wait()
		time.Sleep(time.Minute)
		synctest.Wait()
		if c.sent() != 5 || strings.Count(logs.String(), "dropped a trace") != 1 {
			t.Fatalf("sent %d times, logs %s", c.sent(), logs)
		}
		if !strings.Contains(logs.String(), `"status":503`) || strings.Contains(logs.String(), "x.test") {
			t.Fatalf("the drop must name the connection and status only: %s", logs)
		}
		_ = e.Close()
	})
}

func TestAC15APartialSuccessIsLoggedOnceAndNotResent(t *testing.T) {
	c := &collector{answers: []reply{answer(200, nil, `{"partialSuccess":{"rejectedSpans":2}}`)}}
	logger, logs := logged()
	e := telemetry.Wrap(newMemory(), telemetry.Collector{Connection: connectionName, URL: collectorURL, Network: c},
		logger)
	seeded(t, e, runID, false)
	_ = e.Close()
	if c.sent() != 1 || strings.Count(logs.String(), "partly dropped") != 1 ||
		!strings.Contains(logs.String(), `"rejected":2`) {
		t.Fatalf("sent %d, logs %s", c.sent(), logs)
	}
}

func TestAC20StoppingFlushesWithinItsBoundAndDropsTheRestWithOneLine(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := &collector{answers: []reply{answer(503, map[string]string{retryHeader: "30"}, "")}}
		logger, logs := logged()
		e := telemetry.Wrap(newMemory(), telemetry.Collector{Connection: connectionName, URL: collectorURL, Network: c},
			logger)
		for _, id := range []string{"run_1", "run_2", "run_3"} {
			seeded(t, e, id, false)
		}
		started := time.Now()
		if err := e.Close(); err != nil {
			t.Fatal(err)
		}
		if waited := time.Since(started); waited > 3*time.Second {
			t.Fatalf("the stop waited %s", waited)
		}
		if strings.Count(logs.String(), "dropped traces at stop") != 1 ||
			!strings.Contains(logs.String(), `"traces":3`) {
			t.Fatalf("logs %s", logs)
		}
	})
}
