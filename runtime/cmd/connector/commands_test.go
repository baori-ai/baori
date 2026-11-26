package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/gate"
)

// installed is a wired connector holding its first policy, with the chain parts opened over the same folder.
func installed(t *testing.T, first, second signingKey) (wiredChain, chainParts) {
	t.Helper()
	c := wireChain(t, signed(t, policyWith(1, "", first, second), first))
	if err := c.parts.FirstPolicy(t.Context()); err != nil {
		t.Fatalf("installing the first policy: %v", err)
	}
	parts, err := (wiring{clock: chainClock{}, log: &bytes.Buffer{}}).chainOf(envFrom(c.env), c.dir)
	if err != nil {
		t.Fatalf("opening the chain parts: %v", err)
	}
	return c, parts
}

// @obligation AC-3
// @obligation AC-39
// TestBreakGlassRunsOnTheServer proves "connector break-glass" appends a next policy signed by one new presence key,
// prints the warning for the devices of the previous policy, and holds production with production-break-glass-hold;
// wrong arguments print how to run it.
func TestBreakGlassRunsOnTheServer(t *testing.T) {
	one, two, fresh := newSigningKey(t), newSigningKey(t), newSigningKey(t)
	c, parts := installed(t, one, two)
	current, _, _ := parts.current()
	file, bundle := writeFiles(t, signed(t, policyWith(2, current.Signed.Digest, one, two, fresh), fresh))
	var out bytes.Buffer
	run := local{args: []string{file, bundle}, env: envFrom(c.env), out: &out, clock: chainClock{}}
	if err := breakGlass(t.Context(), run); err != nil {
		t.Fatalf("break glass was refused: %v", err)
	}
	if !strings.Contains(out.String(), "2 devices of the previous policy are no longer trusted") {
		t.Fatalf("break glass printed no device warning: %s", out.String())
	}
	if after, _, _ := parts.current(); after.Policy.Sequence != 2 {
		t.Fatalf("break glass did not append the policy: sequence %d", after.Policy.Sequence)
	}
	if codeOf(parts.keeper.Hold()) != "production-break-glass-hold" {
		t.Fatal("production was not held after break glass")
	}
	if runMain([]string{commandBreakGlass}, envFrom(c.env), &out, nil) != 1 ||
		!strings.Contains(out.String(), "connector break-glass <policy file> <bundle file>") {
		t.Fatalf("break glass with no files did not say how to run it: %s", out.String())
	}
}

// TestBuilderProxyNeedsItsRegistry proves the build's egress proxy refuses to start with no registry named.
func TestBuilderProxyNeedsItsRegistry(t *testing.T) {
	var out bytes.Buffer
	if runMain([]string{commandProxy}, envFrom(nil), &out, nil) != 1 ||
		!strings.Contains(out.String(), "BAORI_BUILDER_REGISTRY") {
		t.Fatalf("the proxy started with no registry: %s", out.String())
	}
}

// @obligation AC-39
// TestWiredGateIsMadeForThePolicyProject proves the wired release gate is made for the project of the policy in
// force and refuses a desired state for another environment, and test environments keep only their latest build.
func TestWiredGateIsMadeForThePolicyProject(t *testing.T) {
	_, parts := installed(t, newSigningKey(t), newSigningKey(t))
	releases, err := (wiring{clock: chainClock{}}).releaseGate(parts, stagingEnv)
	if err != nil {
		t.Fatalf("wiring the release gate: %v", err)
	}
	desired := egret.DesiredState{Environment: "production"}
	if codeOf(releases.Admit(t.Context(), desired, nil, nil)) != gate.CodeWrongEnvironment {
		t.Fatal("a desired state for another environment was admitted")
	}
	if _, err := releases.gateOf(); err != nil || len(releases.gates) != 1 {
		t.Fatalf("the gate was not kept for the policy project: %v", err)
	}
	for env, strict := range map[string]bool{stagingEnv: false, gate.Production: true, "bank-sandbox": true} {
		if (testCopies{parts: parts, env: env}).strict() != strict {
			t.Fatalf("environment %s strict is not %t", env, strict)
		}
	}
}
