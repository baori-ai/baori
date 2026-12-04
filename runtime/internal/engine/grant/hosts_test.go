package grant_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine/grant"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

const (
	carrier  = "carrier"
	loopback = "127.0.0.1"
)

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

// @obligation AC-1206
// @obligation AC-1207
func TestAC1206AC1207ALiveStepOnADatabaseAddressPassesOnlyForThatDatabase(t *testing.T) {
	local := &connections.Postgres{Host: loopback, Port: 5432}
	table := &connections.Table{Format: connections.Format, Connections: map[string]connections.Connection{
		"pg":    {Driver: "postgres", Hosts: []string{loopback}, Postgres: local},
		"my":    {Driver: "mysql", Hosts: []string{loopback}, MySQL: &connections.MySQL{Host: loopback, Port: 3306}},
		carrier: {Driver: connections.DriverHTTP, Hosts: []string{loopback}},
	}}
	for _, connection := range []string{"pg", "my"} {
		step := plan.Step{Tool: connection + "/find-orders", Connection: connection, Hosts: []string{loopback}}
		if err := grant.HostRefusal(table, &step); err != nil {
			t.Fatalf("AC-1206: %s on its declared address was refused: %v", connection, err)
		}
		other := plan.Step{Tool: connection + "/find-orders", Connection: connection, Hosts: []string{"10.0.0.5"}}
		if err := grant.HostRefusal(table, &other); !errors.Is(err, connections.ErrHostRefused) {
			t.Fatalf("AC-1207: %s on an undeclared address passed: %v", connection, err)
		}
	}
	plain := plan.Step{Tool: "t", Connection: carrier, Hosts: []string{loopback}}
	if err := grant.HostRefusal(table, &plain); !errors.Is(err, connections.ErrHostRefused) {
		t.Fatalf("AC-1207: an http connection with an address passed: %v", err)
	}
}
