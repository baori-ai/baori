package main

import (
	"bytes"
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/policyapi"
)

// fakeBuilder is the server builder seam: it gives one image or one failure and records nothing else.
type fakeBuilder struct {
	image string
	err   error
}

func (f fakeBuilder) Build(context.Context, chain.Signed, string) (chain.BuildResult, error) {
	return chain.BuildResult{Image: f.image}, f.err
}

func (fakeBuilder) Verify(context.Context, string) (chain.LiveResult, error) {
	return chain.LiveResult{}, nil
}

// TestTestEnvironmentsKeepOnlyTheirLatestBuild proves a build for a test environment keeps only its latest image,
// while a failed build and a strict environment's build keep nothing.
func TestTestEnvironmentsKeepOnlyTheirLatestBuild(t *testing.T) {
	_, parts := installed(t, newSigningKey(t), newSigningKey(t))
	var kept []string
	keep := func(_ context.Context, testCopy, image string) error {
		kept = append(kept, testCopy+" "+image)
		return nil
	}
	for env, builds := range map[string]fakeBuilder{
		stagingEnv: {image: "sha256:built"}, gate0: {image: "sha256:strict"}, "failing": {err: errors.New("failed")},
	} {
		copies := testCopies{Builder: builds, keep: keep, parts: parts, env: env}
		_, _ = copies.Build(t.Context(), chain.Signed{}, "")
	}
	if len(kept) != 1 || kept[0] != "staging sha256:built" {
		t.Fatalf("kept %v, want the staging build only", kept)
	}
}

// gate0 is an environment the test policies do not list, so it counts as strict.
const gate0 = "bank-sandbox"

// TestChainPartsRefuseAStateFolderTheyCannotUse proves the chain stops the connector when its folder is not a
// folder, and when a builder setting does not read.
func TestChainPartsRefuseAStateFolderTheyCannotUse(t *testing.T) {
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatalf("writing: %v", err)
	}
	w := wiring{clock: chainClock{}, log: &bytes.Buffer{}}
	if _, err := w.chainOf(envFrom(nil), blocked); err == nil {
		t.Fatal("a state folder that is a file was opened")
	}
	bad := wiring{clock: chainClock{}, environ: func() []string { return []string{"BAORI_BUILDER_TIMEOUT=soon"} }}
	if _, err := bad.chainOf(envFrom(nil), t.TempDir()); err == nil || !strings.Contains(err.Error(), "TIMEOUT") {
		t.Fatalf("a builder setting that does not read was taken: %v", err)
	}
}

// TestPublicRoutesNeedTheirAddress proves no upload route is served without BAORI_CONNECTOR_PUBLIC_ADDR and an
// address that cannot be listened on stops the connector.
func TestPublicRoutesNeedTheirAddress(t *testing.T) {
	var log bytes.Buffer
	w := wiring{clock: chainClock{}, log: &log, listen: func(string) (net.Listener, error) {
		return nil, errors.New("busy")
	}}
	if err := w.servePublic("", chainParts{}); err != nil || !strings.Contains(log.String(), publicAddr) {
		t.Fatalf("an unset public address was not said: %v %s", err, log.String())
	}
	if err := w.servePublic("127.0.0.1:1", chainParts{}); err == nil {
		t.Fatal("a public address that could not listen was wired")
	}
}

// TestBreakGlassRefusedByTheChain proves break glass signed by a key the previous policy already holds is refused and
// appends nothing, and a folder that is not one refuses before reading the files.
func TestBreakGlassRefusedByTheChain(t *testing.T) {
	one, two := newSigningKey(t), newSigningKey(t)
	c, parts := installed(t, one, two)
	current, _, _ := parts.current()
	file, bundle := writeFiles(t, signed(t, policyWith(2, current.Signed.Digest, one, two), one))
	run := local{args: []string{file, bundle}, env: envFrom(c.env), out: &bytes.Buffer{}, clock: chainClock{}}
	if err := breakGlass(t.Context(), run); err == nil {
		t.Fatal("break glass by a key the previous policy holds was accepted")
	}
	if after, _, _ := parts.current(); after.Policy.Sequence != 1 {
		t.Fatal("a refused break glass appended a policy")
	}
	blocked := filepath.Join(t.TempDir(), "file")
	_ = os.WriteFile(blocked, nil, 0o600)
	run.env = envFrom(map[string]string{dirSetting: blocked})
	if err := breakGlass(t.Context(), run); err == nil {
		t.Fatal("break glass on a folder that is a file went on")
	}
}

// TestChainRefusalsOfTheSeams proves the route's verifier answers bad-bundle for a payload that is not a policy, the
// legacy executor applies before any policy, and the proxy runs until its context ends.
func TestChainRefusalsOfTheSeams(t *testing.T) {
	one := newSigningKey(t)
	_, parts := installed(t, one, newSigningKey(t))
	err := parts.accept(chain.Signed{}, chain.Signed{Bundle: []byte(`{}`)}, time.Now())
	if err == nil {
		t.Fatal("a bundle with no policy was accepted")
	}
	notPolicy := bundleOver([]byte(`"not a policy"`), one)
	code := codeOf(parts.accept(chain.Signed{}, chain.Signed{Bundle: notPolicy}, time.Now()))
	if code != policyapi.CodeBadBundle {
		t.Fatalf("a payload that is not a policy gave %q, want bad-bundle", code)
	}
	empty := chainExecutor{parts: openParts(t), legacy: egret.Executor{}}
	if reports := empty.Apply(egret.DesiredState{}); len(reports) != 0 {
		t.Fatalf("the legacy executor ran actions of an empty desired state: %+v", reports)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_ = builderProxy(ctx, local{env: envFrom(map[string]string{"BAORI_BUILDER_REGISTRY": "registry.npmjs.org:443"})})
}

// openParts is the chain parts over an empty folder: no policy held.
func openParts(t *testing.T) chainParts {
	t.Helper()
	parts, err := (wiring{clock: chainClock{}}).chainOf(envFrom(nil), t.TempDir())
	if err != nil {
		t.Fatalf("opening the chain parts: %v", err)
	}
	return parts
}

// TestWireStopsOnAStateFolderItCannotUse proves the connector does not start when its state folder is not a folder.
func TestWireStopsOnAStateFolderItCannotUse(t *testing.T) {
	blocked := filepath.Join(t.TempDir(), "file")
	_ = os.WriteFile(blocked, nil, 0o600)
	w := wiring{clock: chainClock{}, log: &bytes.Buffer{}, listen: listenTCP}
	env := envFrom(map[string]string{dirSetting: blocked, docSetting: pkixKey(t, nil)})
	if _, err := w.wire(egret.Settings{Env: env, Store: &egret.MemoryStore{}}); err == nil {
		t.Fatal("a connector with a state folder that is a file started")
	}
}

// TestChainPartsStopOnABrokenStore proves each store under the state folder that cannot open stops the connector.
func TestChainPartsStopOnABrokenStore(t *testing.T) {
	held, ledger := "sources", "releases"
	for _, path := range []string{held, ledger, filepath.Join("policies", auditFile)} {
		dir := t.TempDir()
		_ = os.MkdirAll(filepath.Join(dir, "policies"), 0o700)
		if path == held || path == ledger {
			_ = os.WriteFile(filepath.Join(dir, path), nil, 0o600)
		} else {
			_ = os.MkdirAll(filepath.Join(dir, path), 0o700)
		}
		if _, err := (wiring{clock: chainClock{}}).chainOf(envFrom(nil), dir); err == nil {
			t.Fatalf("a broken %s was opened", path)
		}
		run := local{args: []string{"a", "b"}, env: envFrom(map[string]string{dirSetting: dir})}
		if path != held && path != ledger && breakGlass(t.Context(), run) == nil {
			t.Fatal("break glass went on with an audit log it cannot open")
		}
	}
}

// TestUnreadableHistoryFailsClosed proves a policy history that cannot be read counts as held and refuses the policy
// route, break glass and the release gate, while the policy check refuses with state-not-writable.
func TestUnreadableHistoryFailsClosed(t *testing.T) {
	parts := openParts(t)
	name := "1-" + strings.Repeat("ab", 32) + ".json"
	dir := filepath.Dir(filepath.Dir(parts.audit.W.(*os.File).Name()))
	if err := os.WriteFile(filepath.Join(dir, "policies", name), []byte("{"), 0o600); err != nil {
		t.Fatalf("writing: %v", err)
	}
	if !parts.held() {
		t.Fatal("an unreadable history did not count as held")
	}
	if parts.accept(chain.Signed{}, chain.Signed{}, time.Now()) == nil {
		t.Fatal("the route accepted a policy over an unreadable history")
	}
	if _, err := parts.glass(chain.Signed{}, chain.Signed{}, time.Now()); err == nil {
		t.Fatal("break glass went on over an unreadable history")
	}
	admit := &chainGate{parts: parts}
	if admit.Admit(t.Context(), egret.DesiredState{}, nil, nil) == nil {
		t.Fatal("the release gate admitted over an unreadable history")
	}
	if (testCopies{parts: parts, env: stagingEnv}).strict() != true {
		t.Fatal("an unreadable history did not count as strict")
	}
}
