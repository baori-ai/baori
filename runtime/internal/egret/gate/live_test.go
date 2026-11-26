package gate

import (
	"context"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/observe"
)

var _ egret.ReleaseImages = (*Ledger)(nil)

type quietGuard struct{}

func (quietGuard) Counts(context.Context) (observe.Counts, error) {
	return observe.Counts{}, nil
}

// @obligation AC-33
// TestVerifiedWhenLiveRecorded proves AC-33: for a source target the gate has the server builder build the release's
// source archive, re-derives the projection from the built image, has the builder re-run the made-up case copies and
// the attack fixtures from it, and observed state then carries verified_when_live with the release digest, the case
// test and attack counts and the time; the executor runs the built image.
func TestVerifiedWhenLiveRecorded(t *testing.T) {
	w := newWorld(t, staging, nil)
	w.builder.live = egret.LiveResult{
		CaseTests: egret.CaseTestCounts{Passed: 3}, Attacks: egret.AttackCounts{Held: 5, Failed: 1},
	}
	payload := w.release(rel{noTargets: true})
	wantCode(t, "a source target", w.admit(payload, "", nil, w.ring.a), admitted)
	observer := observe.Observer{Guard: quietGuard{}, Refusals: &observe.Refusals{}, Live: w.ledger.Live}
	observed := observer.Observe(context.Background(), egret.ObservedState{}, w.now)
	want := egret.LiveResult{
		ReleaseDigest: digestOf(payload), CaseTests: egret.CaseTestCounts{Passed: 3},
		Attacks: egret.AttackCounts{Held: 5, Failed: 1}, At: w.now.Unix(),
	}
	if observed.VerifiedWhenLive == nil || *observed.VerifiedWhenLive != want {
		t.Fatalf("got %+v, want %+v", observed.VerifiedWhenLive, want)
	}
	if w.builder.built != 1 || len(w.layout.read) != 1 || w.layout.read[0] != builtImage {
		t.Fatalf("built %d times and read %v, want one build and its image read", w.builder.built, w.layout.read)
	}
	desired := egret.DesiredState{Environment: staging, ReleaseDigest: digestOf(payload)}
	if image, ok := w.ledger.ImageOf(desired); !ok || image != builtImage {
		t.Fatalf("got %q %v, want the built image", image, ok)
	}
}

// @obligation AC-33
// TestFailedBuildLeavesTheRunningRelease proves a failed build, a failed re-run and a connector with no builder refuse
// with their builder codes and change nothing: the last verified-when-live result and the admitted release stay.
func TestFailedBuildLeavesTheRunningRelease(t *testing.T) {
	w := newWorld(t, staging, nil)
	first := w.release(rel{noTargets: true})
	wantCode(t, "the first build", w.admit(first, "", nil, w.ring.a), admitted)
	before := w.ledger.load()
	w.builder.buildErr = chain.Refuse("builder-failed")
	wantCode(t, "a failed build", w.admit(w.release(rel{sequence: 2, noTargets: true}), "", nil, w.ring.a),
		"builder-failed")
	w.builder.buildErr, w.builder.liveErr = nil, chain.Refuse("builder-timeout")
	wantCode(t, "a failed re-run", w.admit(w.release(rel{sequence: 2, noTargets: true}), "", nil, w.ring.a),
		"builder-timeout")
	w.gate.opts.Builder = nil
	wantCode(t, "no builder", w.admit(w.release(rel{sequence: 2, noTargets: true}), "", nil, w.ring.a),
		codeSandboxMissing)
	wantCode(t, "neither a target nor a source", w.admit(w.release(rel{sequence: 2, noTargets: true, noSource: true}),
		"", nil, w.ring.a), CodeImageNotTarget)
	after := w.ledger.load()
	if after.LastSequence != before.LastSequence || *after.Live != *before.Live || len(after.Releases) != 1 {
		t.Fatalf("got %+v, want %+v", after, before)
	}
}

// @obligation AC-30
// TestImageOfAdmittedReleasesOnly proves the executor's image check gives way to the policy: an image target runs only
// when the desired image is one of the admitted release's targets, and a release the gate never admitted runs nothing.
func TestImageOfAdmittedReleasesOnly(t *testing.T) {
	w := newWorld(t, staging, nil)
	payload := w.release(rel{})
	wantCode(t, "an image target", w.admit(payload, imageA, nil, w.ring.a), admitted)
	cases := map[string]struct {
		release, image string
		ok             bool
	}{
		"a target":           {digestOf(payload), imageA, true},
		"not a target":       {digestOf(payload), builtImage, false},
		"no image, no build": {digestOf(payload), "", false},
		"never admitted":     {sourceA, imageA, false},
	}
	for name, c := range cases {
		desired := egret.DesiredState{Environment: staging, ReleaseDigest: c.release, ImageDigest: c.image}
		if _, ok := w.ledger.ImageOf(desired); ok != c.ok {
			t.Fatalf("%s: got %v, want %v", name, ok, c.ok)
		}
	}
	if w.ledger.Live(context.Background()) != nil {
		t.Fatal("an image target recorded a verified-when-live result")
	}
}
