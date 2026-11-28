package main

import (
	"bytes"
	"path/filepath"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/apply"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// wiredPipeline builds the apply pipeline exactly as wire does, with the given settings laid over a server that
// holds no trust policy yet: the first policy files are named but not installed.
func wiredPipeline(t *testing.T, extra map[string]string) *apply.Pipeline {
	t.Helper()
	one := newSigningKey(t)
	file, bundle := writeFiles(t, signed(t, policyWith(1, "", one), one))
	dir := t.TempDir()
	values := map[string]string{
		dirSetting: dir, "BAORI_TRUST_POLICY_FILE": file, "BAORI_TRUST_POLICY_BUNDLE_FILE": bundle,
		feedSetting: filepath.Join(dir, "feed.json"),
	}
	for key, value := range extra {
		values[key] = value
	}
	env := envFrom(values)
	w := wiring{clock: chainClock{}, log: &bytes.Buffer{}, ctx: t.Context()}
	parts, err := w.chainOf(env, dir)
	if err != nil {
		t.Fatal(err)
	}
	roads, err := w.roadOf(env, dir, parts)
	if err != nil {
		t.Fatal(err)
	}
	s := egret.Settings{Env: env, Store: &egret.MemoryStore{}, Environment: stagingEnv}
	pipe, _, err := w.pipeline(s, egret.Pinned{}, parts, roads)
	if err != nil {
		t.Fatal(err)
	}
	return pipe
}

// @obligation AC-17
// TestAC17WiredConnectorRefusesUntilTheDeclaredPolicyIsHeld proves the pipeline wire builds reads
// BAORI_TRUST_POLICY_DIGEST: with the digest set and no policy held, a desired state is refused with policy-unknown,
// and with no digest set the same server applies as before the chain.
func TestAC17WiredConnectorRefusesUntilTheDeclaredPolicyIsHeld(t *testing.T) {
	desired := egret.DesiredState{Environment: stagingEnv}
	declared := wiredPipeline(t, map[string]string{trustDigestSetting: "sha256:" + string(bytes.Repeat([]byte("ab"), 32))})
	if got := codeOf(declared.PolicyCheck.Check(t.Context(), desired)); got != chain.CodePolicyUnknown {
		t.Fatalf("a wired connector with a declared digest and no policy gave %q, want policy-unknown", got)
	}
	undeclared := wiredPipeline(t, nil)
	if err := undeclared.PolicyCheck.Check(t.Context(), desired); err != nil {
		t.Fatalf("a wired connector naming no trust policy refused a desired state: %v", err)
	}
}
