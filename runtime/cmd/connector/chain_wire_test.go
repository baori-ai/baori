package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// @obligation AC-39
// @obligation AC-8
// TestWiredChainTakesTheFirstPolicyAndANextOne proves the real wiring installs the first policy by machine before
// enrolment, takes the next policy PUT straight to the public route, and observed state carries the policy digest,
// sequence and counts with no reach value.
func TestWiredChainTakesTheFirstPolicyAndANextOne(t *testing.T) {
	one, two := newSigningKey(t), newSigningKey(t)
	first := signed(t, policyWith(1, "", one, two), one)
	c := wireChain(t, first)
	if err := c.parts.FirstPolicy(t.Context()); err != nil {
		t.Fatalf("the first policy was not installed by machine: %v", err)
	}
	next := signed(t, policyWith(2, first.Digest, one, two), one)
	if status := c.put(t, next); status != http.StatusCreated {
		t.Fatalf("the next policy answered %d, want 201", status)
	}
	if status := c.put(t, next); status != http.StatusOK {
		t.Fatalf("the same policy again answered %d, want 200", status)
	}
	observed := c.parts.Observe(t.Context(), egret.ObservedState{Health: egret.HealthOK}, time.Time{})
	encoded, _ := json.Marshal(observed)
	if observed.TrustPolicy == nil || observed.TrustPolicy.Digest != next.Digest || observed.TrustPolicy.Sequence != 2 {
		t.Fatalf("observed state did not carry the policy in force: %s", encoded)
	}
	if bytes.Contains(encoded, []byte(canaryReach)) || observed.TrustPolicy.Counts.ReachPeople != 1 {
		t.Fatalf("observed state carried a reach value or miscounted: %s", encoded)
	}
}

// @obligation AC-5
// @obligation AC-39
// TestWiredChainRefusesAnOutsideSignerBeforeStoring proves a policy signed by a key outside the current policy is
// refused on the wired route with 403 and the policies folder stays byte for byte unchanged.
func TestWiredChainRefusesAnOutsideSignerBeforeStoring(t *testing.T) {
	one, two, outside := newSigningKey(t), newSigningKey(t), newSigningKey(t)
	first := signed(t, policyWith(1, "", one, two), one)
	c := wireChain(t, first)
	if err := c.parts.FirstPolicy(t.Context()); err != nil {
		t.Fatalf("installing the first policy: %v", err)
	}
	before := c.folder(t)
	if status := c.put(t, signed(t, policyWith(2, first.Digest, one, two), outside)); status != http.StatusForbidden {
		t.Fatalf("an outside signer answered %d, want 403", status)
	}
	if after := c.folder(t); !maps.Equal(before, after) {
		t.Fatal("the refused policy changed the policies folder")
	}
	audit, _ := os.ReadFile(filepath.Join(c.dir, "policies", auditFile))
	if !bytes.Contains(audit, []byte(chain.EventPolicyRefused)) {
		t.Fatalf("the refusal wrote no audit record: %s", audit)
	}
}

// @obligation AC-4
// @obligation AC-39
// TestWiredChainHoldsThePipelineToThePolicy proves the wired policy check lets a server with no policy apply as
// before the chain, refuses a desired state naming an unknown policy with policy-unknown once a policy is held, and
// the wired executor then runs only what the release ledger admits.
func TestWiredChainHoldsThePipelineToThePolicy(t *testing.T) {
	one, two := newSigningKey(t), newSigningKey(t)
	first := signed(t, policyWith(1, "", one, two), one)
	c := wireChain(t, first)
	parts, err := (wiring{clock: chainClock{}, log: &bytes.Buffer{}}).chainOf(envFrom(c.env), c.dir)
	if err != nil {
		t.Fatalf("opening the chain parts: %v", err)
	}
	desired := egret.DesiredState{Environment: stagingEnv, TrustPolicy: egret.TrustPolicyRef{Digest: first.Digest}}
	check, admit := heldCheck{parts: parts}, &chainGate{parts: parts}
	if check.Check(t.Context(), desired) != nil || admit.Admit(t.Context(), desired, nil, nil) != nil {
		t.Fatal("a server with no policy did not apply as before the chain")
	}
	if err := c.parts.FirstPolicy(t.Context()); err != nil {
		t.Fatalf("installing the first policy: %v", err)
	}
	unknown := desired
	unknown.TrustPolicy.Digest = "sha256:" + strings.Repeat("ab", 32)
	if codeOf(check.Check(t.Context(), unknown)) != chain.CodePolicyUnknown {
		t.Fatal("a desired state naming an unknown policy was not refused with policy-unknown")
	}
	executor := chainExecutor{parts: parts, chained: egret.Executor{Releases: parts.ledger}}
	reports := executor.Apply(egret.DesiredState{Actions: []egret.Action{egret.ActionStart}})
	if len(reports) == 0 || reports[0].Code == "" {
		t.Fatalf("the chained executor ran an image no release admitted: %+v", reports)
	}
}

func codeOf(err error) string {
	var refusal egret.Refusal
	if errors.As(err, &refusal) {
		return refusal.Code
	}
	return ""
}
