//go:build dockerproofs

package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/builder"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/gate"
	"github.com/baori-ai/baori/runtime/internal/egret/sources"
)

// chainProject is the project of the test policies, which the release gate is made for.
const chainProject = "P-01M8A2B3C4D5E6F7G8H9J0K1M2"

// @obligation AC-39
// @obligation AC-71
// TestComposeStagingTakesASourceAndRunsAnImageRelease runs a staging connector through the compose wiring with the
// engine's socket: the next policy goes out with the real baori policy:send; a source archive signed under it is
// uploaded straight to the server, and its release fails closed with builder-sandbox-missing on an engine with no
// VM-class runtime; a release with an image target the policy allows then passes the release gate, which reads the
// image's /var/task layout, and runs.
func TestComposeStagingTakesASourceAndRunsAnImageRelease(t *testing.T) {
	p := ready(t)
	one, two := newSigningKey(t), newSigningKey(t)
	first := signed(t, policyWith(1, "", one, two), one)
	next := signed(t, policyWith(2, first.Digest, one, two), one)
	image := p.agentImage(t)
	archive := []byte("the source archive of the refund helper")
	source := releaseOf(t, releaseSpec{sequence: 1, policy: next.Digest, source: archive})
	p.chainWith(t, first, next, nil, p.withEngine(t, stagingEnv)...)
	p.policySend(t, next)
	sourceBundle := bundleOf(dsse.PayloadTypeRelease, source, one)
	if status := putSource(t, archive, sourceBundle); status != http.StatusCreated {
		t.Fatalf("the source upload answered %d, want 201", status)
	}
	if !p.sandboxed(t) {
		p.refusedWith(t, carried{image: "none", release: sourceBundle}, builder.CodeSandboxMissing)
	}
	staged := releaseOf(t, releaseSpec{sequence: 2, policy: next.Digest, image: image})
	p.runs(t, carried{image: image, release: bundleOf(dsse.PayloadTypeRelease, staged, one)})
}

// @obligation AC-39
// TestComposeProductionNeedsTheCosignatureAndTheApproval runs a production connector through the compose wiring:
// a release with one signature is refused with production-no-cosignature, a co-signed release with no approval
// statement with approval-signer-outside, and with both it runs. The same statement offered for the next release is
// refused with approval-replayed, and a release train applies in order: its second release first is refused with
// approval-binding, then the first and the second run.
func TestComposeProductionNeedsTheCosignatureAndTheApproval(t *testing.T) {
	p := ready(t)
	one, two := newSigningKey(t), newSigningKey(t)
	first := signed(t, policyWith(1, "", one, two), one)
	image := p.agentImage(t)
	var releases [3][]byte
	for i := range releases {
		releases[i] = releaseOf(t, releaseSpec{sequence: int64(i + 1), policy: first.Digest, image: image})
	}
	p.chainWith(t, first, first, nil, p.withEngine(t, gate.Production)...)
	p.refusedWith(t, carried{image: image, release: bundleOf(dsse.PayloadTypeRelease, releases[0], one)},
		gate.CodeNoCosignature)
	both := func(release, approval []byte) carried {
		return carried{image: image, release: bundleOf(dsse.PayloadTypeRelease, release, one, two), approval: approval}
	}
	p.refusedWith(t, both(releases[0], nil), gate.CodeSignerOutside)
	once := approvalOf(t, one, 1, first.Digest, releases[0])
	p.runs(t, both(releases[0], once))
	p.refusedWith(t, both(releases[1], once), gate.CodeReplayed)
	train := approvalOf(t, one, 2, first.Digest, releases[1], releases[2])
	p.refusedWith(t, both(releases[2], train), gate.CodeBinding)
	p.runs(t, both(releases[1], train))
	p.runs(t, both(releases[2], train))
}

// releaseSpec is one release the proofs sign: its sequence, the policy it names, and an image target or the source
// archive it is built from.
type releaseSpec struct {
	sequence int64
	policy   string
	image    string
	source   []byte
}

// releaseOf is the exact bytes of a release.json of the project of the test policies with an empty projection.
func releaseOf(t *testing.T, r releaseSpec) []byte {
	t.Helper()
	doc := map[string]any{
		"schema_version": "1.1.0", "doc_type": "baori.release", "release_id": "R-01M8A4ZK3V9Q7W2X5Y6B8C1D0E",
		"sequence": r.sequence, "previous": nil, "created_at": time.Now().UTC().Format(time.RFC3339),
		"project":      map[string]any{"id": chainProject, "name": "refund-helper"},
		"source":       map[string]any{"commit": "54f0a084805c20daeb19c7e25dc0f87b714faae2", "dirty": false},
		"trust_policy": r.policy, "projection": map[string]any{"agents": []any{}},
	}
	if r.image != "" {
		registry, repository, _ := strings.Cut(agentRepository(), "/")
		doc["targets"] = []any{map[string]any{"platform": "linux/amd64", "image": map[string]any{
			"registry": registry, "repository": repository, "digest": r.image,
		}}}
	}
	if r.source != nil {
		doc["source_build"] = map[string]any{
			"digest": chain.DigestOf(r.source), "platform": "linux/amd64", "size_bytes": len(r.source),
		}
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// approvalOf is the bundle of a production approval statement at sequence for the releases, signed by a strict
// presence key of the policy.
func approvalOf(t *testing.T, signer signingKey, sequence int64, policy string, releases ...[]byte) []byte {
	t.Helper()
	digests := make([]string, 0, len(releases))
	for _, release := range releases {
		digests = append(digests, chain.DigestOf(release))
	}
	raw, err := json.Marshal(map[string]any{
		"schema_version": "1.0.0", "doc_type": "baori.approval-statement", "application": chainProject,
		"environment": gate.Production, "sequence": sequence, "policy_digest": policy, "releases": digests,
		"issued_at": time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		t.Fatal(err)
	}
	return bundleOf(dsse.PayloadTypeApprovalStatement, raw, signer)
}

// writeChain writes one file of a folder the CLI reads.
func writeChain(t *testing.T, dir, name string, data []byte) {
	t.Helper()
	//nolint:gosec // the stand-in's user reads it
	if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
		t.Fatalf("writing %s: %v", name, err)
	}
}

// withEngine is the compose settings of a connector and stand-in in environment, with the engine's socket mounted
// into the connector and its group added.
func (p *proof) withEngine(t *testing.T, environment string) []string {
	t.Helper()
	group, err := p.output("docker", "run", "--rm", "--entrypoint", "/bin/sh", "-v", "/var/run/docker.sock:/s",
		p.lookup("BAORI_TEST_RUNTIME_IMAGE"), "-c", "stat -c %g /s")
	if err != nil {
		t.Fatalf("reading the group of the engine socket: %v: %s", err, group)
	}
	return []string{
		"BAORI_TEST_CONNECTOR_ENVIRONMENT=" + environment,
		"BAORI_TEST_CONNECTOR_DOCKER_SOCKET=/var/run/docker.sock",
		"BAORI_TEST_CONNECTOR_DOCKER_GROUP=" + strings.TrimSpace(group),
	}
}

// agentRepository is where the proof pushes its agent image: the image registry of the Docker proofs.
func agentRepository() string {
	return strings.TrimSuffix(os.Getenv("BAORI_TEST_IMAGE_REGISTRY"), "/") + "/baori-chain-agent"
}

// agentImage builds the B26 layout of an agent with no plans, pushes it to the proofs' registry and gives its
// digest, which the engine then resolves locally by repository and digest as the layout reader names it.
func (p *proof) agentImage(t *testing.T) string {
	t.Helper()
	if os.Getenv("BAORI_TEST_IMAGE_REGISTRY") == "" {
		t.Fatal("the release compose proofs push to the image registry of npm run test:dockerproofs; " +
			"set BAORI_TEST_IMAGE_REGISTRY to it")
	}
	dir := t.TempDir()
	files := map[string]string{
		"Dockerfile":        "FROM scratch\nCOPY task /var/task\nCMD [\"/var/task/agent\"]\n",
		"task/entries.json": "{}\n", "task/tools.json": "{}\n", "task/plans/.keep": "",
	}
	writeTree(t, dir, files)
	tag := agentRepository() + ":proof"
	if err := p.run("docker", "build", "-q", "-t", tag, dir); err != nil {
		t.Fatalf("building the agent image: %v", err)
	}
	if err := p.run("docker", "push", "-q", tag); err != nil {
		t.Fatalf("pushing the agent image: %v", err)
	}
	pushed, err := p.output("docker", "image", "inspect", "--format", "{{join .RepoDigests \"\\n\"}}", tag)
	if err != nil {
		t.Fatalf("reading the pushed digest: %v: %s", err, pushed)
	}
	for line := range strings.SplitSeq(strings.TrimSpace(pushed), "\n") {
		if repository, digest, ok := strings.Cut(line, "@"); ok && repository == agentRepository() {
			return digest
		}
	}
	t.Fatalf("the pushed agent image has no digest in %s: %q", agentRepository(), pushed)
	return ""
}

// writeTree writes the files of a build context under dir.
func writeTree(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(name)), 0o755); err != nil { //nolint:gosec // a test build
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil { //nolint:gosec // a build input
			t.Fatal(err)
		}
	}
}

// sandboxed reports whether the engine registered a VM-class runtime, in which case a source build would really run.
func (p *proof) sandboxed(t *testing.T) bool {
	t.Helper()
	runtimes, err := p.output("docker", "info", "--format", "{{json .Runtimes}}")
	if err != nil {
		t.Fatalf("reading the engine's runtimes: %v", err)
	}
	return strings.Contains(runtimes, `"`+builder.RuntimeGVisor+`"`) || strings.Contains(runtimes, builder.RuntimeKata)
}

// policySend sends the policy with the real baori CLI, as the person would from the laptop.
func (p *proof) policySend(t *testing.T, policy chain.Signed) {
	t.Helper()
	cli := filepath.Join(p.root, "packages", "baori", "bin", "baori.js")
	if _, err := os.Stat(filepath.Join(p.root, "packages", "baori", "dist")); err != nil {
		t.Fatal("the baori CLI is not built; run npm run build -w packages/baori")
	}
	work := t.TempDir()
	trust := filepath.Join(work, ".baori", "trust")
	if err := os.MkdirAll(trust, 0o700); err != nil {
		t.Fatal(err)
	}
	writeChain(t, trust, "trust-policy.json", policy.Payload)
	writeChain(t, trust, "trust-policy.sigstore.json", policy.Bundle)
	send := exec.CommandContext(t.Context(), "node", cli, "policy:send", "--to", publicURL) //nolint:gosec // the CLI
	send.Dir, send.Env = work, append(os.Environ(), "NODE_OPTIONS=")
	if out, err := send.CombinedOutput(); err != nil {
		t.Fatalf("baori policy:send failed: %v: %s", err, out)
	}
}

// putSource uploads a source archive with its release bundle to the connector's public route.
func putSource(t *testing.T, archive, bundle []byte) int {
	t.Helper()
	url := publicURL + "/_baori/v1/sources/" + chain.DigestOf(archive)
	request, _ := http.NewRequestWithContext(t.Context(), http.MethodPut, url, bytes.NewReader(archive))
	request.Header.Set("Content-Type", "application/zstd")
	request.Header.Set(sources.BundleHeader, base64.RawURLEncoding.EncodeToString(bundle))
	answer, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("uploading the source: %v", err)
	}
	_ = answer.Body.Close()
	return answer.StatusCode
}

// carried is what one document of the stand-in names and carries: the image digest ("none" for a source target) and
// the exact bytes of the release and approval bundles, nil for none.
type carried struct {
	image    string
	release  []byte
	approval []byte
}

// modeWith asks the stand-in for a good document naming the image and carrying the bundles, handed over its own
// route, and gives its config version.
func (p *proof) modeWith(t *testing.T, c carried) string {
	t.Helper()
	var answer map[string]string
	encode := func(raw []byte) string {
		if raw == nil {
			return ""
		}
		return base64.StdEncoding.EncodeToString(raw)
	}
	ask := struct {
		Mode     string `json:"mode"`
		Image    string `json:"image_digest"`
		Bundles  bool   `json:"bundles"`
		Release  string `json:"release_bundle"`
		Approval string `json:"approval_bundle"`
	}{Mode: "good", Image: c.image, Bundles: true, Release: encode(c.release), Approval: encode(c.approval)}
	if err := p.call(http.MethodPost, standInURL+"/stand-in/mode", ask, &answer); err != nil {
		t.Fatalf("asking for a document: %v", err)
	}
	return answer["config_version"]
}

// refusedWith asks for a document and waits until the connector refuses it with code.
func (p *proof) refusedWith(t *testing.T, c carried, code string) {
	t.Helper()
	before := p.observed(t, func(egret.ObservedState) bool { return true })
	seen := before.Refusals.Release + before.Refusals.Approval
	p.modeWith(t, c)
	p.observed(t, func(o egret.ObservedState) bool {
		return o.Refusals.Release+o.Refusals.Approval > seen && o.LastRefusal != nil && o.LastRefusal.Code == code
	})
}

// runs asks for a document and waits until the connector applies it.
func (p *proof) runs(t *testing.T, c carried) {
	t.Helper()
	config := p.modeWith(t, c)
	p.observed(t, func(o egret.ObservedState) bool { return o.ConfigVersion == config })
}
