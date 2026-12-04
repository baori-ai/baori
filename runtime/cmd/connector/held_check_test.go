package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// TestAC17HeldCheckFailsClosedWhenADigestIsDeclared proves a server whose BAORI_TRUST_POLICY_DIGEST names a first
// policy refuses every desired state with policy-unknown until a policy is held, a server naming no trust policy
// applies as before, and once the policy is held the policy check decides for both.
// @obligation SD-05
func TestAC17HeldCheckFailsClosedWhenADigestIsDeclared(t *testing.T) {
	one, two := newSigningKey(t), newSigningKey(t)
	first := signed(t, policyWith(1, "", one, two), one)
	c := wireChain(t, first)
	parts, err := (wiring{ctx: t.Context(), clock: chainClock{}, log: &bytes.Buffer{}}).chainOf(envFrom(c.env), c.dir)
	if err != nil {
		t.Fatalf("opening the chain parts: %v", err)
	}
	named := egret.DesiredState{Environment: stagingEnv, TrustPolicy: egret.TrustPolicyRef{Digest: first.Digest}}
	unknown := named
	unknown.TrustPolicy.Digest = "sha256:" + strings.Repeat("ab", 32)
	declared := heldCheckOf(parts, envFrom(map[string]string{trustDigestSetting: first.Digest}))
	undeclared := heldCheckOf(parts, envFrom(map[string]string{}))
	before := []struct {
		name    string
		check   heldCheck
		desired egret.DesiredState
		want    string
	}{
		{"declared, the named policy before it arrives", declared, named, chain.CodePolicyUnknown},
		{"declared, an empty desired state", declared, egret.DesiredState{}, chain.CodePolicyUnknown},
		{"declared, another policy", declared, unknown, chain.CodePolicyUnknown},
		{"no trust policy named", undeclared, named, ""},
	}
	for _, tc := range before {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.check.Check(t.Context(), tc.desired)
			if got := codeOf(err); got != tc.want || (tc.want == "" && err != nil) {
				t.Errorf("got %q (%v), want %q", got, err, tc.want)
			}
		})
	}
	if err := c.parts.FirstPolicy(t.Context()); err != nil {
		t.Fatalf("installing the first policy: %v", err)
	}
	for name, check := range map[string]heldCheck{"declared": declared, "undeclared": undeclared} {
		if got := codeOf(check.Check(t.Context(), unknown)); got != chain.CodePolicyUnknown {
			t.Errorf("%s, once held: an unknown policy gave %q, want policy-unknown", name, got)
		}
	}
}
