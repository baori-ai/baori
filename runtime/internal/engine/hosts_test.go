package engine_test

import (
	"log/slog"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const carrierStep = `{"id":"track","kind":"tool","tool":"track-parcel","access":"read","connection":"carrier",` +
	`"hosts":[%HOSTS%]}`

func carrierTable() *connections.Table {
	return &connections.Table{Format: connections.Format, Connections: map[string]connections.Connection{
		"carrier": {Driver: connections.DriverHTTP, Hosts: []string{"api.carrier.example"}},
		"maps":    {Driver: connections.DriverHTTP, Hosts: []string{"api.maps.example"}},
	}}
}

func onEngine(b *bench, mode string, table *connections.Table) {
	b.engine.Close()
	b.engine = engine.New(engine.Options{
		Store: b.store, Worker: b.stub, Hub: b.hub, Mode: mode, IDs: b.ids, Connections: table,
		Logger: slog.New(slog.DiscardHandler),
	})
}

func TestAc9ALiveToolStepReachesOnlyItsConnectionsHosts(t *testing.T) {
	cases := []struct {
		name, mode, hosts string
		table             *connections.Table
		refusal           string
	}{
		{"its own host", engine.ModeLive, `"api.carrier.example"`, carrierTable(), ""},
		{
			"another connection's host", engine.ModeLive, `"api.maps.example"`, carrierTable(),
			"connection carrier may reach only api.carrier.example, not api.maps.example",
		},
		{"an IP literal", engine.ModeLive, `"203.0.113.7"`, carrierTable(), "may not reach the address 203.0.113.7"},
		{
			"no connections file", engine.ModeLive, `"api.carrier.example"`, nil,
			"started with no connections file",
		},
		{"fakes mode is unchanged", engine.ModeFakes, `"api.maps.example"`, nil, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				onEngine(b, tc.mode, tc.table)
				b.stub.On("track", outputs("value"))
				step := strings.Replace(carrierStep, "%HOSTS%", tc.hosts, 1)
				runID := b.runToRest(decodePlan(t, grantedPlan(`["carrier:read"]`, step)), map[string]any{})
				calls := len(b.stub.CallsTo(workertest.EndpointExecute, "track"))
				if tc.refusal == "" {
					expect(t, "status", b.status(runID), store.RunCompleted)
					expect(t, "worker calls", calls, 1)
					return
				}
				expect(t, "status", b.status(runID), store.RunFailed)
				expect(t, "worker calls", calls, 0)
				finished := typed(b.events(runID), events.TypeStepFinished)
				if len(finished) != 1 || !strings.Contains(finished[0].Error, tc.refusal) {
					t.Fatalf("want a refusal naming %q, got %+v", tc.refusal, finished)
				}
			})
		})
	}
}
