package connections_test

import (
	"errors"
	"net/http"
	"net/url"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
)

const corp = "models.corp.test"

func exactNetwork(
	t *testing.T, address string, loopback bool, answers ...string,
) (*vendortest.Server, http.RoundTripper) {
	t.Helper()
	s := vendortest.New(corp, "other.corp.test")
	t.Cleanup(s.Close)
	resolver := vendortest.NewResolver().Answer(corp, answers...).Answer("other.corp.test", "10.0.0.9")
	table := &connections.Table{Format: 1, Connections: map[string]connections.Connection{
		pay: {Driver: "compatible", Hosts: []string{corp, "other.corp.test"}},
	}}
	parsed, _ := url.Parse(address)
	fence := connections.Fence{Resolver: resolver, Dial: s.Dial, Roots: s.Roots()}
	return s, table.Exact(pay, fence, 0, connections.ServerOf(parsed, loopback))
}

func TestAC8APrivateServerIsReachedOnlyAtItsExactHostAndPortOverHTTPS(t *testing.T) {
	s, network := exactNetwork(t, "https://"+corp+":8443/v1", false, "10.0.0.5")
	if status, _, err := fetch(t, network, "https://"+corp+":8443/v1/chat/completions"); err != nil || status != 200 {
		t.Fatalf("the declared private server must be reached, got %d %v", status, err)
	}
	for _, address := range []string{
		"https://" + corp + ":9443/v1", "http://" + corp + ":8443/v1", "https://other.corp.test:8443/v1",
	} {
		if _, _, err := fetch(t, network, address); !errors.Is(err, connections.ErrFenced) {
			t.Errorf("%s must be refused by the fence, got %v", address, err)
		}
	}
	if len(s.Seen()) != 1 {
		t.Errorf("only the declared server must be reached, got %d requests", len(s.Seen()))
	}
}

func TestAC21ASameMachineServerIsReachedOnlyWhenItsConnectionAllowsIt(t *testing.T) {
	_, refused := exactNetwork(t, "https://"+corp+":4318", false, "127.0.0.1")
	if _, _, err := fetch(t, refused, "https://"+corp+":4318/v1/traces"); !errors.Is(err, connections.ErrFenced) {
		t.Errorf("a model server on this machine must be refused, got %v", err)
	}
	_, allowed := exactNetwork(t, "https://"+corp+":4318", true, "127.0.0.1")
	if status, _, err := fetch(t, allowed, "https://"+corp+":4318/v1/traces"); err != nil || status != 200 {
		t.Errorf("a collector on this machine at its exact port must be reached, got %d %v", status, err)
	}
	if _, _, err := fetch(t, allowed, "https://"+corp+":4317/v1/traces"); !errors.Is(err, connections.ErrFenced) {
		t.Errorf("another port on this machine must be refused, got %v", err)
	}
}

func TestAC3ARedirectOffTheDeclaredHostIsRefused(t *testing.T) {
	s, network := exactNetwork(t, "https://"+corp, false, "203.0.113.10")
	s.Script(vendortest.Answer{Location: "https://other.corp.test/v1"})
	if _, _, err := fetch(t, network, "https://"+corp+"/v1"); !errors.Is(err, connections.ErrFenced) {
		t.Errorf("a redirect to another host must be refused, got %v", err)
	}
	if len(s.Seen()) != 1 {
		t.Errorf("the redirect target must receive nothing, got %d requests", len(s.Seen()))
	}
}
