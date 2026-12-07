package policyapi

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// TestObservedCanary proves observed state built over a policy whose reach lists a canary email and number carries
// the digest, the sequence and integer counts, and neither the email nor the number anywhere in its JSON.
//
// @obligation AC-7
func TestObservedCanary(t *testing.T) {
	first, second := newTestKey(t), newTestKey(t)
	policy := signedPolicy(t, policyOfKeys(3, chain.DigestOf([]byte("2")), first, second), first)
	store := &memoryStore{history: []chain.Signed{policy}}
	people := &seams.FakePeopleStore{}
	if err := people.Put(context.Background(), seams.PeopleDocument{
		Digest: chain.DigestOf([]byte(canaryEmail + canaryNumber)), People: []string{canaryEmail, canaryNumber},
	}); err != nil {
		t.Fatal(err)
	}
	if none := Summary(store)(context.Background()); none == nil || none.Counts.ReachPeople != 0 {
		t.Fatalf("got %+v, want no reach people without a people store", none)
	}
	summary := SummaryWith(store, people)(context.Background())
	want := egret.PolicySummary{Digest: policy.Digest, Sequence: 3, Counts: egret.PolicyCounts{
		Keys: 2, People: 2, CIIdentities: 0, ReachPeople: 2, ReachDomains: 1, ReachSystems: 1, Environments: 1,
	}}
	if summary == nil || *summary != want {
		t.Fatalf("the summary is %+v, want %+v", summary, want)
	}
	observed := egret.ObservedState{
		Environment: stagingName, Release: "r1", Health: egret.HealthOK, At: 10, TrustPolicy: summary,
	}
	if err := observed.Valid(); err != nil {
		t.Fatalf("observed state with the summary is out of shape: %v", err)
	}
	raw, _ := json.Marshal(observed)
	for _, canary := range []string{canaryEmail, canaryNumber, "31600000000", "example.test"} {
		if strings.Contains(string(raw), canary) {
			t.Fatalf("observed state carries a reach value: %s", raw)
		}
	}
}

// TestSummaryLeavesThePartOut proves no policy, an unreadable store and an unreadable policy each give no summary.
func TestSummaryLeavesThePartOut(t *testing.T) {
	stores := map[string]*memoryStore{
		"no policy yet":        {},
		"an unreadable store":  {failRead: errors.New("disk gone")},
		"an unreadable policy": {history: []chain.Signed{{Digest: chain.DigestOf([]byte("x")), Payload: []byte("x")}}},
	}
	for name, store := range stores {
		if summary := Summary(store)(context.Background()); summary != nil {
			t.Fatalf("%s gave a summary: %+v", name, summary)
		}
	}
}
