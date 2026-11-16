package telemetry_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/telemetry"
)

func TestAC12NoCanaryLeavesInAnyExportedByteWithCaptureContentOff(t *testing.T) {
	c := &collector{}
	logger, logs := logged()
	e := telemetry.Wrap(newMemory(), telemetry.Collector{
		Connection: connectionName, URL: collectorURL, Network: c,
		Headers: map[string]string{"Authorization": "Basic " + canaryKey},
	}, logger)
	seeded(t, e, runID, false)
	_ = e.Close()
	for _, canary := range canaries() {
		if strings.Contains(string(c.bodies[0]), canary) || strings.Contains(logs.String(), canary) {
			t.Errorf("%s left in a span or a log line", canary)
		}
	}
}

func TestAC11WithCaptureContentOnContentAppearsOnlyInTheContentAttributes(t *testing.T) {
	stored := runEvents()
	run := store.Run{ID: runID, Agent: agentName, TraceID: traceID, RootSpan: rootSpan, Created: at(0).Time}
	for _, span := range telemetry.Spans(run, stored, true) {
		if strings.Contains(span.Name, "CANARY") || strings.Contains(span.Error, "CANARY") {
			t.Errorf("content in the span %s", span.Name)
		}
		checkContentOnlyWhereAllowed(t, span.Attrs)
	}
	off := telemetry.Spans(run, runEvents(), false)
	for _, span := range off {
		for _, attr := range span.Attrs {
			if attr.Key == "baori.run.input" || attr.Key == "baori.step.output" {
				t.Errorf("content kept with captureContent off under %s", attr.Key)
			}
		}
	}
}

func TestAC17TheCollectorHeaderIsSentAndAppearsInNoSpanOrLog(t *testing.T) {
	c := &collector{}
	e := exported(t, c, false)
	_ = e.Close()
	if c.headers[0].Get("Authorization") != "Basic "+canaryKey {
		t.Fatalf("the collector header must reach the collector, got %v", c.headers[0])
	}
	if strings.Contains(string(c.bodies[0]), canaryKey) {
		t.Fatal("the header value appears in the trace")
	}
}

func TestFR23AFailedRunCarriesItsCatalogCodeOnlyAsItsStatus(t *testing.T) {
	stored := slices.Concat(runEvents()[:7], []events.Event{{
		Type: events.TypeRunError, Timestamp: at(12), Code: "budget-exceeded", Message: errorCanary,
	}})
	run := store.Run{ID: runID, Agent: agentName, TraceID: traceID, RootSpan: rootSpan, Created: at(0).Time}
	root := telemetry.Spans(run, stored, false)[0]
	if !root.Failed || root.Error != "budget-exceeded" {
		t.Fatalf("root %+v", root)
	}
}

func checkContentOnlyWhereAllowed(t *testing.T, attrs []telemetry.Attr) {
	t.Helper()
	for _, attr := range attrs {
		text, _ := attr.Value.(string)
		if strings.Contains(text, "CANARY") && attr.Key != "baori.run.input" && attr.Key != "baori.step.output" {
			t.Errorf("content under %s", attr.Key)
		}
		if strings.Contains(text, canaryKey) {
			t.Errorf("the key left under %s", attr.Key)
		}
	}
}
