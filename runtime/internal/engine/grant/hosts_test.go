package grant_test

import (
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine/grant"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

const carrier = "carrier"

func on(hosts ...string) plan.Step {
	return plan.Step{Tool: "t", Connection: carrier, Hosts: hosts}
}

func TestAc9ALiveStepNamesOnlyItsConnectionsHosts(t *testing.T) {
	table := &connections.Table{Format: connections.Format, Connections: map[string]connections.Connection{
		carrier: {Driver: connections.DriverHTTP, Hosts: []string{"api.carrier.example"}},
	}}
	cases := []struct {
		name  string
		table *connections.Table
		step  plan.Step
		want  error
	}{
		{"no connection", nil, plan.Step{Tool: "t"}, nil},
		{"its own host", table, on("api.carrier.example"), nil},
		{"another host", table, on("x.example"), connections.ErrHostRefused},
		{"no connections file", nil, on(), grant.ErrNoConnections},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := grant.HostRefusal(tc.table, &tc.step)
			if tc.want == nil && err != nil || tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatalf("want %v, got %v", tc.want, err)
			}
		})
	}
}
