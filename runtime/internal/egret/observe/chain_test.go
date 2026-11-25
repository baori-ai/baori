package observe

import (
	"context"
	"io"
	"reflect"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/apply"
)

const releaseDigest = "sha256:7d1e0c3b2a4f5968e7d6c5b4a3f2e1d0c9b8a7f6e5d4c3b2a1f0e9d8c7b6a5f4"

// @obligation AC-36
// TestObserverFillsTheChainPartsFromItsProviders proves the observer carries the trust policy summary, the last build
// with the builder counters and the live result from its providers, counts release, policy and approval refusals
// under their own classes, and leaves every part out with no provider bound.
func TestObserverFillsTheChainPartsFromItsProviders(t *testing.T) {
	refusals := NewRefusals(clock{now: time.Unix(100, 0)}, io.Discard, sequence())
	for _, class := range []string{apply.ClassRelease, apply.ClassPolicy, apply.ClassPolicy, apply.ClassApproval} {
		refusals.Refused(class, "a-code")
	}
	bare := &Observer{Guard: fixedGuard{}, Refusals: refusals}
	plain := bare.Observe(context.Background(), egret.ObservedState{}, time.Time{})
	none := egret.ObservedState{Refusals: egret.Refusals{Release: 1, Policy: 2, Approval: 1}}
	if got, want := chainOf(plain), chainOf(none); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v with no provider, want %+v", got, want)
	}
	summary := &egret.PolicySummary{Digest: releaseDigest, Sequence: 2, Counts: egret.PolicyCounts{Keys: 3}}
	build := &egret.BuildState{State: egret.BuildBuilt, ReleaseDigest: releaseDigest}
	builder := &egret.BuilderCounts{BuildsRun: 1}
	live := &egret.LiveResult{ReleaseDigest: releaseDigest, CaseTests: egret.CaseTestCounts{Passed: 2}, At: 90}
	bound := &Observer{
		Guard: fixedGuard{}, Refusals: refusals,
		Policy: func(context.Context) *egret.PolicySummary { return summary },
		Build: func(context.Context) (*egret.BuildState, *egret.BuilderCounts) {
			return build, builder
		},
		Live: func(context.Context) *egret.LiveResult { return live },
	}
	observed := bound.Observe(context.Background(), egret.ObservedState{Health: egret.HealthOK}, time.Time{})
	want := egret.ObservedState{
		Refusals: none.Refusals, TrustPolicy: summary, Build: build, Builder: builder, VerifiedWhenLive: live,
	}
	if got := chainOf(observed); !reflect.DeepEqual(got, chainOf(want)) {
		t.Fatalf("got %+v, want the providers' parts %+v", got, chainOf(want))
	}
	if err := observed.Valid(); err != nil {
		t.Fatalf("got %v for the observed state, want it valid", err)
	}
}

// chainOf keeps the refusal counts and the observed-state 1.1.0 parts of an observed state.
func chainOf(observed egret.ObservedState) egret.ObservedState {
	return egret.ObservedState{
		Refusals: observed.Refusals, TrustPolicy: observed.TrustPolicy, Build: observed.Build,
		Builder: observed.Builder, VerifiedWhenLive: observed.VerifiedWhenLive,
	}
}
