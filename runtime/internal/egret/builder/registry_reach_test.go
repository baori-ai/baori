package builder

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

// proxyHosts gives the /etc/hosts lines the build's proxy was created with.
func proxyHosts(t *testing.T, docker *standin) []string {
	t.Helper()
	host, _ := docker.creates(buildName("a") + "-proxy")["HostConfig"].(map[string]any)
	listed, _ := host["ExtraHosts"].([]any)
	hosts := []string{}
	for _, one := range listed {
		line, _ := one.(string)
		hosts = append(hosts, line)
	}
	return hosts
}

// @obligation AC-28
// TestProxyIsToldTheRegistryAddresses proves the egress proxy, which joins the build's internal network and so cannot
// use the engine's DNS server under gVisor, is created with the registry's IPv4 addresses in its /etc/hosts, the
// regression the builder-sandbox CI job showed as every fetch refused; a registry that does not resolve, or is given
// as an address, adds none and is never looked up.
func TestProxyIsToldTheRegistryAddresses(t *testing.T) {
	docker := newStandin(RuntimeGVisor)
	if _, err := fixture(t, docker, "a").Build(t.Context(), release("a"), digestOf("a")); err != nil {
		t.Fatal(err)
	}
	if got := proxyHosts(t, docker); !slices.Equal(got, []string{"registry.npmjs.org:104.16.1.34"}) {
		t.Fatalf("the proxy was told %v", got)
	}
	b := fixture(t, newStandin(RuntimeGVisor))
	b.lookup = func(context.Context, string) ([]string, error) { return []string{"2606:4700::6810:122"}, nil }
	if got := b.registryHosts(t.Context()); !slices.Equal(got, []string{"registry.npmjs.org:2606:4700::6810:122"}) {
		t.Fatalf("a registry with IPv6 alone gave %v", got)
	}
	b.lookup = func(context.Context, string) ([]string, error) { return nil, errors.New("no such host") }
	if got := b.registryHosts(t.Context()); got != nil {
		t.Fatalf("a registry that does not resolve gave %v", got)
	}
	b.lookup = func(context.Context, string) ([]string, error) { t.Fatal("an address was looked up"); return nil, nil }
	for _, registry := range []string{"10.0.0.5:443", "no-port"} {
		b.cfg.Registry = registry
		if got := b.registryHosts(t.Context()); got != nil {
			t.Fatalf("the registry %s gave %v", registry, got)
		}
	}
}

// @obligation AC-28
// TestBuildNeverAsksForANewerNpm proves a build is told not to ask the registry for a newer npm: that GET /npm is no
// package of the build, and in the builder-sandbox CI job its refusal failed builds that fetched nothing else.
func TestBuildNeverAsksForANewerNpm(t *testing.T) {
	b := fixture(t, newStandin(RuntimeGVisor))
	if env := b.sandbox("x", "x", canaries{}, "build").Env; !slices.Contains(env, "npm_config_update_notifier=false") {
		t.Fatalf("the build may ask for a newer npm: %v", env)
	}
}

// @obligation AC-59
// TestUnansweredRegistryIsNotCalledAForeignHost proves a build whose fetch the registry left unanswered fails with
// builder-host-refused and a sentence saying the registry did not answer, never one calling the registry a host that
// is not the registry, as the builder-sandbox CI job printed.
func TestUnansweredRegistryIsNotCalledAForeignHost(t *testing.T) {
	docker := newStandin(RuntimeGVisor)
	docker.behave = func(name string, _ []string) outcome {
		if strings.HasSuffix(name, "-proxy") {
			return outcome{logs: `{"event":"builder-host-refused","host":"registry.npmjs.org:443","method":"GET",` +
				`"path":"/left-pad","reason":"registry-unanswered"}` + "\n" +
				`{"event":"builder-host-refused","host":"codeload.github.com:443"}` + "\n"}
		}
		return outcome{exit: 1}
	}
	_, err := fixture(t, docker, "a").Build(t.Context(), release("a"), digestOf("a"))
	if !codeIs(err, CodeHostRefused) || strings.Contains(err.Error(), "which is not the package registry") ||
		!strings.Contains(err.Error(), "registry.npmjs.org:443 did not answer") ||
		!strings.Contains(err.Error(), "GET /left-pad") {
		t.Fatalf("got %v", err)
	}
}
