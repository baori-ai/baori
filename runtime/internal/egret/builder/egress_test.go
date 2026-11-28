package builder

import (
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/builder/egressproxy"
)

// caLog is a proxy log that publishes a fresh build CA.
func caLog(t *testing.T) string {
	t.Helper()
	ca, err := egressproxy.NewCA("registry.npmjs.org", time.Now())
	if err != nil {
		t.Fatalf("making the CA: %v", err)
	}
	t.Cleanup(ca.Destroy)
	return string(egressproxy.CALine(ca.PEM()))
}

// TestBuildTrustsOnlyTheProxyCA proves the build is told to trust the build's CA alone, for npm and pip, and the
// builder puts that certificate into the build's scratch once the proxy has published it.
func TestBuildTrustsOnlyTheProxyCA(t *testing.T) {
	logs := caLog(t)
	docker := newStandin(RuntimeGVisor)
	docker.behave = func(string, []string) outcome { return outcome{logs: logs} }
	b := fixture(t, docker, "a")
	run := preparedRun(t, b)
	if err := b.trustBuildCA(t.Context(), run); err != nil {
		t.Fatalf("trusting the build's CA: %v", err)
	}
	if got := docker.put[run.builder]; !slices.Equal(got, []string{".ca/", egressproxy.TrustFile}) {
		t.Fatalf("put %v into the scratch", got)
	}
	env := b.sandbox(run.name, run.name, canaries{}, "build").Env
	for _, name := range []string{"npm_config_cafile", "NODE_EXTRA_CA_CERTS", "PIP_CERT", "REQUESTS_CA_BUNDLE"} {
		if !slices.Contains(env, name+"="+caPath) {
			t.Fatalf("the build is not told %s: %v", name, env)
		}
	}
}

// TestAProxyWithNoCAFailsTheBuild proves a proxy that never publishes its CA, or whose log cannot be read, fails the
// build before it runs, on synctest's clock.
func TestAProxyWithNoCAFailsTheBuild(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		docker := newStandin(RuntimeGVisor)
		docker.caPEM = nil
		docker.behave = func(string, []string) outcome { return outcome{logs: "starting\n"} }
		b := fixture(t, docker, "a")
		run := preparedRun(t, b)
		if err := b.trustBuildCA(t.Context(), run); !codeIs(err, CodeFailed) {
			t.Fatalf("a proxy with no CA got %v", err)
		}
		run.proxy = "gone"
		if err := b.trustBuildCA(t.Context(), run); err == nil {
			t.Fatal("a proxy whose log cannot be read gave no error")
		}
	})
}

// preparedRun makes the build's network, its proxy and its created builder container.
func preparedRun(t *testing.T, b *Builder) *sandboxRun {
	t.Helper()
	run := &sandboxRun{name: buildName("a")}
	if err := b.egress(t.Context(), run); err != nil {
		t.Fatalf("starting the egress: %v", err)
	}
	id, err := b.docker.Create(t.Context(), b.sandbox(run.name, run.name, canaries{}, "build"))
	if err != nil {
		t.Fatalf("creating the builder: %v", err)
	}
	run.builder = id
	return run
}
