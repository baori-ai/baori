package grant_test

import (
	"errors"
	"strings"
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

func TestAc9ALiveStepWithNoConnectionReachesNothing(t *testing.T) {
	if err := grant.HostRefusal(nil, &plan.Step{Tool: "t"}); err != nil {
		t.Fatalf("a step with no connection and no hosts must pass and reach nothing, got %v", err)
	}
	err := grant.HostRefusal(nil, &plan.Step{Tool: "t", Hosts: []string{"api.carrier.example"}})
	want := "tool t names the hosts api.carrier.example but no connection, so it reaches nothing. " +
		"Declare the connection on the tool and build again"
	if !errors.Is(err, connections.ErrHostRefused) || !strings.Contains(err.Error(), want) {
		t.Fatalf("a step with hosts and no connection must be refused with %q, got %v", want, err)
	}
}

func TestAc9ALiveStepOnAConnectionTheFileDoesNotDeclareIsRefused(t *testing.T) {
	table := &connections.Table{Format: connections.Format, Connections: map[string]connections.Connection{}}
	err := grant.HostRefusal(table, &plan.Step{Tool: "t", Connection: carrier})
	want := "tool t runs on connection carrier, which the connections file does not declare. " +
		"Run baori build and start the guard again"
	if !errors.Is(err, grant.ErrUnknownConnection) || !strings.Contains(err.Error(), want) {
		t.Fatalf("an undeclared connection must be refused with %q, got %v", want, err)
	}
}
