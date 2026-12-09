package observe

import (
	"bytes"
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/apply"
	"github.com/baori-ai/baori/runtime/internal/egret/asks"
)

type ticking struct{ now *time.Time }

func (c ticking) Now() time.Time                           { *c.now = c.now.Add(time.Second); return *c.now }
func (ticking) Sleep(context.Context, time.Duration) error { return nil }

func digestN(n int) string { return fmt.Sprintf("sha256:%064x", n) }

func newReleases() *Releases {
	start := time.Unix(1_800_000_000, 0)
	return NewReleases(ticking{now: &start})
}

// @obligation AC-13
// TestAC13TheNewestThirtyTwoRefusedReleasesAreKeptNewestFirst proves the list stops at the limit, drops the oldest and
// lists the newest first, each with its digest, environment, code and time alone.
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC13TheNewestThirtyTwoRefusedReleasesAreKeptNewestFirst(t *testing.T) {
	r := newReleases()
	for n := 1; n <= asks.MaxRefusedReleases; n++ {
		r.RefusedRelease(environment, digestN(n), "release-outside-policy")
	}
	if got := r.List(); len(got) != 32 || got[0].Release != digestN(32) || got[31].Release != digestN(1) {
		t.Fatalf("at the limit: got %d entries, first %v", len(got), got[0])
	}
	r.RefusedRelease(environment, digestN(33), "release-outside-policy")
	got := r.List()
	if len(got) != 32 || got[0].Release != digestN(33) || got[31].Release != digestN(2) {
		t.Fatalf("past the limit: got %d entries, newest %v oldest %v", len(got), got[0], got[31])
	}
	if got[0].Environment != environment || got[0].Code != "release-outside-policy" || got[0].At == 0 {
		t.Fatalf("got %+v, want environment, code and time", got[0])
	}
}

// @obligation AC-13
// TestAC13ARepeatedRefusalIsOneEntryAndShapesOffTheContractAreNotKept proves the same release refused again for the
// same reason is one entry moved to the front, another reason or environment is its own entry, and a digest,
// environment or code off its shape is left out.
func TestAC13ARepeatedRefusalIsOneEntryAndShapesOffTheContractAreNotKept(t *testing.T) {
	r := newReleases()
	r.RefusedRelease(stagingEnv, digestN(1), "release-outside-policy")
	r.RefusedRelease(stagingEnv, digestN(2), "release-outside-policy")
	r.RefusedRelease(stagingEnv, digestN(1), "release-outside-policy")
	r.RefusedRelease(stagingEnv, digestN(1), "image-refused")
	r.RefusedRelease(environment, digestN(1), "image-refused")
	for _, bad := range [][3]string{
		{stagingEnv, "sha256:abc", "x-y"}, {"Staging!", digestN(3), "x-y"}, {stagingEnv, digestN(3), "Bad Code"},
	} {
		r.RefusedRelease(bad[0], bad[1], bad[2])
	}
	got := r.List()
	if len(got) != 4 || got[0].Environment != environment || got[1].Code != "image-refused" ||
		got[2].Release != digestN(1) || got[3].Release != digestN(2) {
		t.Fatalf("got %+v", got)
	}
	got[0].Code = "changed"
	if r.List()[0].Code == "changed" {
		t.Fatal("the list handed out its own storage")
	}
}

// @obligation AC-13
// TestAC13TheObserverFillsRefusedReleasesFromTheList proves the Releases lister feeds observed state.
func TestAC13TheObserverFillsRefusedReleasesFromTheList(t *testing.T) {
	r := newReleases()
	r.RefusedRelease(stagingEnv, digestN(1), "release-outside-policy")
	observer := &Observer{Guard: fixedGuard{}, Refusals: NewRefusals(clock{}, &bytes.Buffer{}, nil), Releases: r.List}
	got := observer.Observe(context.Background(), egret.ObservedState{Health: egret.HealthOK}, time.Time{})
	if len(got.RefusedReleases) != 1 || got.RefusedReleases[0].Release != digestN(1) {
		t.Fatalf("got %+v", got.RefusedReleases)
	}
}

// @obligation AC-14
// TestAC14ARecordingCountsAsRefusalsDoAndKeepsTheRelease proves the joined recorder counts by class as before and
// keeps the release too.
func TestAC14ARecordingCountsAsRefusalsDoAndKeepsTheRelease(t *testing.T) {
	refusals := NewRefusals(clock{now: time.Unix(1_800_000_000, 0)}, &bytes.Buffer{}, nil)
	r := newReleases()
	var rec apply.Recorder = NewRecording(refusals, r)
	rec.Refused(apply.ClassRelease, "release-outside-policy")
	rec.(apply.ReleaseRecorder).RefusedRelease(stagingEnv, digestN(1), "release-outside-policy")
	counts, last := refusals.Read()
	if counts.Release != 1 || last == nil || len(r.List()) != 1 {
		t.Fatalf("got %+v %+v %v", counts, last, r.List())
	}
}
