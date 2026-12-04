package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/apply"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/gate"
)

// @obligation AC-30
// @obligation AC-39
// TestChainStaysOnOnceAPolicyWasHeld proves a server that once held a trust policy keeps the chain on when its
// policies folder empties: the policy check refuses with policy-unknown and the release gate with
// release-policy-unknown, never falling back to the single BAORI_IMAGE_KEY check.
func TestChainStaysOnOnceAPolicyWasHeld(t *testing.T) {
	c, parts := installed(t, newSigningKey(t), newSigningKey(t))
	current, _, err := parts.current()
	if err != nil || !parts.held() {
		t.Fatalf("got %v, want the installed policy held", err)
	}
	files, err := filepath.Glob(filepath.Join(c.dir, "policies", "[1-9]*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("got %v %v, want the stored policy files", files, err)
	}
	for _, file := range files {
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
	}
	if !parts.held() {
		t.Fatal("an emptied policies folder fell back to the single image key check")
	}
	desired := egret.DesiredState{
		Environment: stagingEnv, TrustPolicy: egret.TrustPolicyRef{Digest: current.Signed.Digest, Sequence: 1},
	}
	if code := codeOf((heldCheck{parts: parts}).Check(t.Context(), desired)); code != chain.CodePolicyUnknown {
		t.Fatalf("the policy check gave %q, want policy-unknown", code)
	}
	admit := &chainGate{parts: parts}
	if code := codeOf(admit.Admit(t.Context(), desired, nil, nil)); code != gate.CodePolicyUnknown {
		t.Fatalf("the release gate gave %q, want release-policy-unknown", code)
	}
}

// @obligation AC-30
// TestDesiredStateLetThroughBeforeThePolicyIsTriedAgain proves a desired state the gate let through before the first
// policy arrived, when the policy arrives before the executor runs it, runs neither executor and is tried again on
// the next sync, when the gate checks it against the policy.
func TestDesiredStateLetThroughBeforeThePolicyIsTriedAgain(t *testing.T) {
	one, two := newSigningKey(t), newSigningKey(t)
	c := wireChain(t, signed(t, policyWith(1, "", one, two), one))
	parts, err := (wiring{ctx: t.Context(), clock: chainClock{}}).chainOf(envFrom(c.env), c.dir)
	if err != nil {
		t.Fatalf("opening the chain parts: %v", err)
	}
	desired := egret.DesiredState{Environment: stagingEnv, Actions: []egret.Action{egret.ActionStart}}
	if err := (&chainGate{parts: parts}).Admit(t.Context(), desired, nil, nil); err != nil {
		t.Fatalf("a server with no policy refused: %v", err)
	}
	if err := c.parts.FirstPolicy(t.Context()); err != nil {
		t.Fatalf("installing the first policy: %v", err)
	}
	executor := chainExecutor{parts: parts, chained: egret.Executor{Releases: parts.ledger}}
	reports := executor.Apply(desired)
	if !slices.Equal(reports, []egret.Report{{Code: apply.CodeRetry}}) {
		t.Fatalf("got %+v, want the desired state tried again on the next sync", reports)
	}
}

// TestNoLegacyMemoryChecksNothing proves chain parts with no memory of unchecked desired states, as a test wires them,
// remember nothing and report nothing unchecked.
func TestNoLegacyMemoryChecksNothing(t *testing.T) {
	var none *legacyRuns
	desired := egret.DesiredState{Environment: stagingEnv}
	none.mark(&desired)
	if none.took(desired) {
		t.Fatal("no memory reported a desired state unchecked")
	}
}
