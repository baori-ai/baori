package connections_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
)

func TestAC40ANConnectionWithNoLivePolicyKeepsTheSafeDefaults(t *testing.T) {
	table := &connections.Table{Connections: map[string]connections.Connection{pay: {Driver: stripeDriver}}}
	policy := table.Policy(pay)
	attempt := policy.Attempt(context.Background(), time.Now())
	if attempt != 30*time.Second || policy.Retries != 2 || policy.MaxAnswer != 1<<20 ||
		!slices.Equal(policy.Ports, []int{443}) || policy.IdempotencyHeader != "" {
		t.Errorf("the defaults must hold, got %+v", policy)
	}
	if door := table.DoorOf(pay); door.Scheme != https || !slices.Equal(door.Ports, []int{443}) {
		t.Errorf("the door must be https on 443, got %+v", door)
	}
}

func TestAC40ADeclaredLivePolicyIsReadAndATimeoutNeverRunsPastTheCallersDeadline(t *testing.T) {
	none := 0
	declared := &connections.Live{
		Timeout: "45s", Retries: &none, MaxAnswer: 2048, Ports: []int{8443},
		IdempotencyHeader: "Idem",
	}
	table := &connections.Table{Connections: map[string]connections.Connection{pay: {Live: declared}}}
	policy := table.Policy(pay)
	if policy.Timeout != 45*time.Second || policy.Retries != 0 || policy.MaxAnswer != 2048 ||
		!slices.Equal(policy.Ports, []int{8443}) || policy.IdempotencyHeader != "Idem" {
		t.Errorf("the declared policy must be read, got %+v", policy)
	}
	now := time.Now()
	if got := policy.Attempt(context.Background(), now); got != 45*time.Second {
		t.Errorf("with no deadline the attempt is the timeout, got %s", got)
	}
	short, cancel := context.WithDeadline(context.Background(), now.Add(10*time.Second))
	defer cancel()
	if got := policy.Attempt(short, now); got != 10*time.Second {
		t.Errorf("the attempt must end at the caller's deadline, got %s", got)
	}
	long, stop := context.WithDeadline(context.Background(), now.Add(time.Minute))
	defer stop()
	if got := (connections.Policy{}).Attempt(long, now); got != time.Minute {
		t.Errorf("with no timeout declared the attempt runs to the caller's deadline, got %s", got)
	}
}

func TestAC3AnMCPConnectionUsesItsOwnAddressSchemeAndPort(t *testing.T) {
	cases := map[string]connections.Door{
		"http://tracker.test/mcp":       {Scheme: "http", Ports: []int{80}},
		"https://tracker.test/mcp":      {Scheme: https, Ports: []int{443}},
		"https://tracker.test:9443/mcp": {Scheme: https, Ports: []int{9443}},
	}
	for address, want := range cases {
		table := &connections.Table{Connections: map[string]connections.Connection{
			"tracker": {Driver: connections.DriverMCP, Settings: map[string]any{urlSetting: address}},
		}}
		if got := table.DoorOf("tracker"); got.Scheme != want.Scheme || !slices.Equal(got.Ports, want.Ports) {
			t.Errorf("%s must open %+v, got %+v", address, want, got)
		}
	}
}

func TestAC2AHostThatDoesNotResolveIsRefusedBeforeAnythingIsSent(t *testing.T) {
	s, _, table := fenced(t, connections.Connection{})
	network := table.Network(pay, connections.Fence{Resolver: vendortest.NewResolver(), Dial: s.Dial}, 0)
	if _, _, err := fetch(t, network, "https://"+vendor+"/"); !errors.Is(err, connections.ErrFenced) ||
		!strings.Contains(err.Error(), "does not resolve") {
		t.Errorf("an unknown host must be refused, got %v", err)
	}
}

func TestAC28NoConnectionsFileKeyOpensLoopback(t *testing.T) {
	for _, key := range []string{`"loopback":true`, `"live":{"loopback":true}`, `"fence":{}`, `"test":true`} {
		document := `{"format":1,"connections":{"local":{"driver":"stripe","settings":{},"env":[],` + key + `}}}`
		if _, err := connections.Parse([]byte(document)); !errors.Is(err, connections.ErrInvalid) {
			t.Errorf("the key %s must be refused, got %v", key, err)
		}
	}
	document := `{"format":1,"connections":{"local":{"driver":"stripe","settings":{"loopback":true,"test":"on"},` +
		`"env":[],"hosts":["localhost"],"server":"https://localhost","live":{"timeout":"5s","retries":1,` +
		`"maxAnswer":10,"ports":[443],"idempotencyHeader":"Idem"},"headers":{"X-Loopback":"on"}}}}`
	table, err := connections.Parse([]byte(document))
	if err != nil {
		t.Fatalf("every key must parse: %v", err)
	}
	resolver := vendortest.NewResolver().Answer("localhost", "127.0.0.1")
	s := vendortest.New("localhost")
	defer s.Close()
	network := table.Network("local", connections.Fence{Resolver: resolver, Dial: s.Dial, Roots: s.Roots()}, 0)
	if _, _, err := fetch(t, network, "https://localhost/"); !errors.Is(err, connections.ErrFenced) {
		t.Errorf("no compiled key may open loopback, got %v", err)
	}
}
