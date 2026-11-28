package engine_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret/engine"
)

// replies answers each call from a function and records the bodies of the network creates.
type replies struct {
	create  func(body map[string]any) int
	created []map[string]any
	gateway string
}

func (r *replies) RoundTrip(req *http.Request) (*http.Response, error) {
	recorder := httptest.NewRecorder()
	switch {
	case strings.HasSuffix(req.URL.Path, "/networks/create"):
		data, _ := io.ReadAll(req.Body)
		var body map[string]any
		_ = json.Unmarshal(data, &body)
		r.created = append(r.created, body)
		recorder.WriteHeader(r.create(body))
		_, _ = io.WriteString(recorder, `{"message":"invalid option"}`)
	default:
		_, _ = io.WriteString(recorder, r.gateway)
	}
	return recorder.Result(), nil
}

// TestAC33CreateNetworkAsksForGatewayIsolationWhereTheEngineAcceptsIt proves an internal network asks for the isolated
// gateway modes, one an engine refuses is made again without them, and a plain network asks for none.
func TestAC33CreateNetworkAsksForGatewayIsolationWhereTheEngineAcceptsIt(t *testing.T) {
	accepting := &replies{create: func(map[string]any) int { return http.StatusCreated }}
	internal := engine.Network{Name: "n", Internal: true}
	if err := engine.Over(accepting).CreateNetwork(context.Background(), internal); err != nil {
		t.Fatal(err)
	}
	options, _ := accepting.created[0]["Options"].(map[string]any)
	if options["com.docker.network.bridge.gateway_mode_ipv4"] != "isolated" ||
		options["com.docker.network.bridge.gateway_mode_ipv6"] != "isolated" {
		t.Fatalf("options = %v, want both gateway modes isolated", options)
	}
	refusing := &replies{create: func(body map[string]any) int {
		if body["Options"] != nil {
			return http.StatusBadRequest
		}
		return http.StatusCreated
	}}
	if err := engine.Over(refusing).CreateNetwork(context.Background(), internal); err != nil {
		t.Fatalf("an engine that refuses the option got %v", err)
	}
	if len(refusing.created) != 2 || refusing.created[1]["Options"] != nil {
		t.Fatalf("creates = %v, want a second one without options", refusing.created)
	}
	plain := &replies{create: func(map[string]any) int { return http.StatusCreated }}
	_ = engine.Over(plain).CreateNetwork(context.Background(), engine.Network{Name: "n"})
	if plain.created[0]["Options"] != nil {
		t.Fatalf("a plain network asked for %v", plain.created[0]["Options"])
	}
}

// TestAC33GatewaysReadsBothAddressFamilies proves the gateways of a network are read from its address plan.
func TestAC33GatewaysReadsBothAddressFamilies(t *testing.T) {
	fake := &replies{gateway: `{"IPAM":{"Config":[{"Gateway":"172.30.0.1"},{"Gateway":"fd00::1"},{"Subnet":"x"}]}}`}
	got, err := engine.Over(fake).Gateways(context.Background(), "n")
	if err != nil || !slices.Equal(got, []string{"172.30.0.1", "fd00::1"}) {
		t.Fatalf("got %v %v", got, err)
	}
}
