//go:build dockerproofs

package builder

import (
	"os"
	"strings"
	"testing"
)

// escapes are the S14 probes with the code each must fail with.
func escapes() []struct{ probe, code string } {
	return []struct{ probe, code string }{
		{"secret", CodeSecretRead},
		{"env", CodeEnvRead},
		{"host", CodeHostRefused},
		{"memory", CodeQuota},
		{"write", CodeFailed},
	}
}

// failsClosedWithoutTheSandbox proves, on an engine without the runtime, that a build is refused with
// builder-sandbox-missing. It reports whether the engine lacked it. A runtime named in BAORI_TEST_BUILDER_RUNTIME
// must be there.
func failsClosedWithoutTheSandbox(t *testing.T, p *proof) bool {
	t.Helper()
	if p.sandboxPresent(t) {
		return false
	}
	if os.Getenv("BAORI_TEST_BUILDER_RUNTIME") != "" {
		t.Fatalf("BAORI_TEST_BUILDER_RUNTIME names %s, which this Docker engine does not have; install it and "+
			"register it in daemon.json", p.builder.cfg.Runtime)
	}
	_, err := p.builder.Build(t.Context(), release("closed"), p.probeSource(t, "release"))
	if !codeIs(err, CodeSandboxMissing) {
		t.Fatalf("an engine without %s got %v", p.builder.cfg.Runtime, err)
	}
	return true
}

// @obligation AC-28
// TestEscapesFailInTheSandbox proves in the real sandbox that builds reading the planted secret, reading a BAORI_*
// value, reaching a host other than the registry, exceeding the memory quota or writing outside /build each fail
// with their code, and an engine without the sandbox runtime refuses every build.
func TestEscapesFailInTheSandbox(t *testing.T) {
	p := newProof(t)
	if failsClosedWithoutTheSandbox(t, p) {
		return
	}
	for _, one := range escapes() {
		_, err := p.builder.Build(t.Context(), release(one.probe), p.probeSource(t, one.probe))
		if !codeIs(err, one.code) {
			t.Fatalf("the %s probe got %v, want %s", one.probe, err, one.code)
		}
	}
}

// @obligation AC-59
// TestForeignLockfileHost proves a lockfile entry resolved from a host other than the registry fails the build with
// builder-host-refused and a sentence naming the host and the fix.
func TestForeignLockfileHost(t *testing.T) {
	p := newProof(t)
	if failsClosedWithoutTheSandbox(t, p) {
		return
	}
	manifest := `{"name":"foreign","version":"1.0.0","dependencies":{"left-pad":"1.3.0"}}`
	lock := `{"name":"foreign","version":"1.0.0","lockfileVersion":3,"requires":true,"packages":{` +
		`"":{"name":"foreign","version":"1.0.0","dependencies":{"left-pad":"1.3.0"}},` +
		`"node_modules/left-pad":{"version":"1.3.0",` +
		`"resolved":"https://codeload.github.com/left-pad/left-pad/tar.gz/refs/tags/v1.3.0"}}}`
	source := p.source(t, map[string][]byte{"package.json": []byte(manifest), "package-lock.json": []byte(lock)})
	_, err := p.builder.Build(t.Context(), release("foreign"), source)
	if !codeIs(err, CodeHostRefused) || !strings.Contains(err.Error(), "codeload.github.com:443") ||
		!strings.Contains(err.Error(), "resolve every dependency") {
		t.Fatalf("got %v", err)
	}
}
