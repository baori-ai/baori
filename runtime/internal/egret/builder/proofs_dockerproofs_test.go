//go:build dockerproofs

package builder

import (
	"archive/tar"
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/engine"
)

// repoRoot is the repository root seen from this package.
const repoRoot = "../../../.."

// or gives value, or fallback when value is empty.
func or(value, fallback string) string {
	if value != "" {
		return value
	}
	return fallback
}

// proof is a real builder over the Docker engine the proofs run against, with the images the proof scripts built.
type proof struct {
	builder *Builder
	docker  *engine.Client
	held    map[string][]byte
}

// newProof makes a builder over BAORI_TEST_DOCKER_SOCKET with the runtime BAORI_TEST_BUILDER_RUNTIME names, runsc
// when it is not set.
func newProof(t *testing.T) *proof {
	t.Helper()
	docker := engine.Dial(or(os.Getenv("BAORI_TEST_DOCKER_SOCKET"), "/var/run/docker.sock"))
	cfg := Defaults()
	cfg.Runtime = or(os.Getenv("BAORI_TEST_BUILDER_RUNTIME"), RuntimeGVisor)
	cfg.Image = or(os.Getenv("BAORI_TEST_BUILDER_IMAGE"), "baori-builder")
	cfg.ProxyImage = or(os.Getenv("BAORI_TEST_PROXY_IMAGE"), "baori-connector")
	cfg.StateDir = t.TempDir()
	cfg.MinFree = 1 << 20
	cfg.EnvNames = []string{"BAORI_CONNECTOR_DIR", "BAORI_EGRET_TOKEN"}
	held := map[string][]byte{}
	built := New(Options{Config: cfg, Docker: docker, Sources: sources{held: held}})
	return &proof{builder: built, docker: docker, held: held}
}

// sandboxPresent reports whether the engine has the runtime the proof builds with.
func (p *proof) sandboxPresent(t *testing.T) bool {
	t.Helper()
	info, err := p.docker.Info(t.Context())
	if err != nil {
		t.Fatalf("the Docker engine did not answer: %v", err)
	}
	_, ok := info.Runtimes[p.builder.cfg.Runtime]
	return ok
}

// probeSource packs the S14 fixture with probe.txt naming one probe, and gives its digest. The fixture's manifest and
// lockfile keep a .fixture name so the repo's own tooling never reads them as a package.
func (p *proof) probeSource(t *testing.T, probe string) string {
	t.Helper()
	files := map[string][]byte{"probe.txt": []byte(probe + "\n")}
	for name, fixture := range map[string]string{
		"package.json":      "package.fixture.json",
		"package-lock.json": "package-lock.fixture.json",
		"postinstall.js":    "postinstall.js",
	} {
		files[name] = readS14Fixture(t, fixture)
	}
	return p.source(t, files)
}

// readS14Fixture reads one file of the S14 fixture folder.
func readS14Fixture(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(repoRoot, "docker", "runtime", "spike-s14", name)) //nolint:gosec // a fixture
	if err != nil {
		t.Fatalf("reading the S14 fixture: %v", err)
	}
	return body
}

// source packs files as source.tar.zst through pack.mjs and holds it under its digest.
func (p *proof) source(t *testing.T, files map[string][]byte) string {
	t.Helper()
	var plain bytes.Buffer
	tw := tar.NewWriter(&plain)
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		_ = tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(files[name]))})
		_, _ = tw.Write(files[name])
	}
	_ = tw.Close()
	script := filepath.Join(repoRoot, "docker", "runtime", "spike-s14", "pack.mjs")
	pack := exec.CommandContext(t.Context(), "node", script) //nolint:gosec // the repository's own pack script
	pack.Stdin = &plain
	packed, err := pack.Output()
	if err != nil {
		t.Fatalf("packing the source with node: %v", err)
	}
	digest := chain.DigestOf(packed)
	p.held[digest] = packed
	return digest
}
