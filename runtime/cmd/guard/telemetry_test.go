package main

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/telemetry"
)

const (
	collectorHost = "collector.test"
	collectorAuth = "LANGFUSE_AUTH"
	collectorKey  = "Basic CANARY-collector-key"
)

func tracesTable(address string) *connections.Table {
	return &connections.Table{Format: 1, Connections: map[string]connections.Connection{
		"traces": {
			Driver: driverOTLP, Settings: map[string]any{urlSetting: address}, Hosts: []string{collectorHost},
			Env: []connections.EnvKey{{Setting: "headers.authorization", Key: collectorAuth}},
		},
	}}
}

func tracesServing(t *testing.T) serving {
	t.Helper()
	return serving{logger: slog.New(slog.DiscardHandler), env: func(key string) string {
		return map[string]string{collectorAuth: collectorKey}[key]
	}}
}

func endRun(t *testing.T, held store.Store) {
	t.Helper()
	run := store.Run{ID: "run_1", Agent: refundAgent, TraceID: strings.Repeat("a", 32), RootSpan: strings.Repeat("b", 16)}
	if err := held.CreateRun(run); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{events.TypeRunStarted, events.TypeRunFinished} {
		event := events.Event{Type: kind, Timestamp: events.Stamp{Time: time.Now()}}
		if _, err := held.AppendEvent(run.ID, event); err != nil {
			t.Fatal(err)
		}
	}
	_ = held.Close()
}

func collectorAt(t *testing.T, address string) (*vendortest.Server, store.Store) {
	t.Helper()
	s := vendortest.New(collectorHost)
	t.Cleanup(s.Close)
	fence := connections.Fence{
		Resolver: vendortest.NewResolver().Answer(collectorHost, "127.0.0.1"), Dial: s.Dial, Roots: s.Roots(),
	}
	return s, exporting(tracesServing(t), tracesTable(address), memory.New(), fence)
}

func TestAC14WithNoOTLPConnectionTheStoreIsNotWrappedAndNothingIsSent(t *testing.T) {
	held := memory.New()
	for _, table := range []*connections.Table{nil, compatibleTable("https://api.mistral.ai/v1", mistralHost)} {
		if got := exporting(tracesServing(t), table, held, connections.Fence{}); got != held {
			t.Fatalf("a guard with no trace connection must keep its store as it is, got %T", got)
		}
	}
}

func TestAC21ACollectorOnThisMachineIsReachedAtItsExactHostAndPort(t *testing.T) {
	s, held := collectorAt(t, "https://"+collectorHost+":4318")
	if _, ok := held.(*telemetry.Exporter); !ok {
		t.Fatalf("an otlp connection must wrap the store, got %T", held)
	}
	endRun(t, held)
	seen := s.Seen()
	if len(seen) != 1 || seen[0].Path != "/v1/traces" || s.Dialed()[0] != "127.0.0.1:4318" {
		t.Fatalf("seen %+v dialled %v", seen, s.Dialed())
	}
}

func TestAC17TheCollectorHeaderReachesOnlyTheDeclaredCollector(t *testing.T) {
	s, held := collectorAt(t, "https://"+collectorHost+":4318")
	endRun(t, held)
	if seen := s.Seen(); len(seen) != 1 || seen[0].Header.Get("authorization") != collectorKey ||
		strings.Contains(string(seen[0].Body), "CANARY") {
		t.Fatalf("seen %+v", seen)
	}
}
