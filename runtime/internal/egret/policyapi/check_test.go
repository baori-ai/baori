package policyapi

import (
	"context"
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

func desiredNaming(digest string, sequence int64) egret.DesiredState {
	named := egret.TrustPolicyRef{Digest: digest, Sequence: sequence}
	return egret.DesiredState{Environment: stagingName, TrustPolicy: named}
}

func codeIn(err error) string {
	var refusal egret.Refusal
	if errors.As(err, &refusal) {
		return refusal.Code
	}
	return ""
}

// TestUnknownPolicyRefused proves a desired state naming a policy digest the server has not received is refused with
// policy-unknown and the sentence that tells the person to send it with baori policy:send, a refusal the pipeline
// tries again at the next sync rather than keeping it, and once the policy is stored the same desired state passes.
//
// @obligation AC-4
func TestUnknownPolicyRefused(t *testing.T) {
	first, second := newTestKey(t), newTestKey(t)
	policy := signedPolicy(t, policyOfKeys(1, "", first, second), first)
	store := &memoryStore{}
	check := Check{Store: store}
	err := check.Check(context.Background(), desiredNaming(policy.Digest, 1))
	if codeIn(err) != chain.CodePolicyUnknown || !chain.Passing(codeIn(err)) {
		t.Fatalf("an unknown policy was not refused with policy-unknown: %v", err)
	}
	want := "Send the trust policy straight to this server with baori policy:send, then sync again."
	if chain.Sentence(codeIn(err)) != want {
		t.Fatalf("policy-unknown has the sentence %q", chain.Sentence(codeIn(err)))
	}
	if history, _ := store.History(); len(history) != 0 {
		t.Fatalf("the policy check stored something")
	}
	store.history = []chain.Signed{policy}
	if err := check.Check(context.Background(), desiredNaming(policy.Digest, 1)); err != nil {
		t.Fatalf("the same desired state was refused once the policy arrived: %v", err)
	}
}

// TestEarlierPolicyAndSequenceMismatch proves a policy accepted earlier still passes, and a sequence that disagrees
// with the stored policy, or a store that cannot be read, is refused by name.
func TestEarlierPolicyAndSequenceMismatch(t *testing.T) {
	first, second := newTestKey(t), newTestKey(t)
	one := signedPolicy(t, policyOfKeys(1, "", first, second), first)
	two := signedPolicy(t, policyOfKeys(2, one.Digest, first, second), first)
	store := &memoryStore{history: []chain.Signed{one, two}}
	check := Check{Store: store}
	if err := check.Check(context.Background(), desiredNaming(one.Digest, 1)); err != nil {
		t.Fatalf("a policy accepted earlier was refused: %v", err)
	}
	if code := codeIn(check.Check(context.Background(), desiredNaming(two.Digest, 3))); code != CodeSequenceMismatch {
		t.Fatalf("a disagreeing sequence answered %q", code)
	}
	store.failRead = errors.New("disk gone")
	unknown := chain.DigestOf([]byte("unknown"))
	if code := codeIn(check.Check(context.Background(), desiredNaming(unknown, 1))); code != chain.CodeStateNotWritable {
		t.Fatalf("an unreadable store answered %q", code)
	}
}
