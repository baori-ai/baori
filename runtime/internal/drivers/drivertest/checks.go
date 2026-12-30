package drivertest

import (
	"errors"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

// RemoveNeverDeletesData proves Remove stops what runs, deletes nothing, lists the data it kept and leaves that data
// in the inventory.
func RemoveNeverDeletesData(t T, s Setup) {
	t.Helper()
	environment := Attach(t, s)
	Deploy(t, s, environment, 1)
	removed, err := s.Driver.Remove(t.Context(), environment)
	if err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if len(removed.Stopped) == 0 || len(removed.KeptData) == 0 {
		t.Errorf("Remove stopped %v and kept %v, want both listed", ids(removed.Stopped), ids(removed.KeptData))
	}
	if deleted := s.Deleted(); len(deleted) > 0 {
		t.Errorf("Remove deleted %v, want nothing deleted", deleted)
	}
	left, err := s.Driver.Inventory(t.Context(), environment.Location)
	if err != nil {
		t.Fatalf("Inventory after Remove: %v", err)
	}
	for _, kept := range removed.KeptData {
		if !contains(ids(left), kept.ID) {
			t.Errorf("the kept data %s is gone from the inventory after Remove", kept.ID)
		}
	}
}

// DeployKeepsPinnedVersions proves a release a run pins is kept through the next deploy, a rollback moves the front
// door back to it, and a release no run pins is not kept.
func DeployKeepsPinnedVersions(t T, s Setup) {
	t.Helper()
	environment := Attach(t, s)
	first := Deploy(t, s, environment, 1)
	s.Pin(first.Digest)
	second := Deploy(t, s, environment, 2)
	if second.Digest != Digest(2) || !contains(second.Kept, first.Digest) {
		t.Errorf("release 2 is %s keeping %v, want %s keeping the pinned %s", second.Digest, second.Kept, Digest(2),
			first.Digest)
	}
	back, err := s.Rollback(t.Context(), environment)
	if err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if back.Digest != first.Digest || s.Current(environment) != first.Digest {
		t.Errorf("rollback went to %s with the front door on %s, want %s", back.Digest, s.Current(environment),
			first.Digest)
	}
	s.Unpin(first.Digest)
	third := Deploy(t, s, environment, 3)
	if contains(third.Kept, first.Digest) || contains(third.Kept, second.Digest) {
		t.Errorf("release 3 kept %v, want no release that no run pins", third.Kept)
	}
	if deleted := s.Deleted(); len(deleted) > 0 {
		t.Errorf("deploy and rollback deleted %v, want nothing deleted", deleted)
	}
}

// EstimateAlwaysLabelled proves every estimate is labelled an estimate, in a currency, never negative, with a basis,
// and that one of an environment not made yet is given too.
func EstimateAlwaysLabelled(t T, s Setup) {
	t.Helper()
	environment := Attach(t, s)
	for _, scaling := range []drivers.Scaling{
		{},
		{Lanes: 2, Reserved: 1, MemoryMB: 1024, SleepAfter: 15 * time.Minute},
		{Lanes: 200, Reserved: 50, MemoryMB: 10240, SleepAfter: time.Hour},
	} {
		if _, err := s.Driver.EstimateCost(t.Context(), drivers.EnvironmentRef{}, scaling); err != nil {
			t.Fatalf("EstimateCost for %+v before an environment is made: %v", scaling, err)
		}
		estimate, err := s.Driver.EstimateCost(t.Context(), environment, scaling)
		if err != nil {
			t.Fatalf("EstimateCost for %+v: %v", scaling, err)
		}
		if estimate.Label != drivers.EstimateLabel || estimate.Currency == "" || estimate.Monthly < 0 ||
			len(estimate.Basis) == 0 {
			t.Errorf("EstimateCost for %+v gave %+v, want the label %q, a currency, a basis and no negative number",
				scaling, estimate, drivers.EstimateLabel)
		}
	}
}

// InventoryByTags proves the inventory lists what the driver made, every item carrying the location's tags.
func InventoryByTags(t T, s Setup) {
	t.Helper()
	environment := Attach(t, s)
	Deploy(t, s, environment, 1)
	items, err := s.Driver.Inventory(t.Context(), environment.Location)
	if err != nil {
		t.Fatalf("Inventory: %v", err)
	}
	if len(items) == 0 {
		t.Errorf("the inventory is empty after a deploy")
	}
	for _, item := range items {
		for key, want := range s.Location.Tags {
			if item.Tags[key] != want {
				t.Errorf("the item %s %s has tag %s=%q, want %q", item.Kind, item.ID, key, item.Tags[key], want)
			}
		}
	}
}

// RefusesUnsignedAndWrongKey proves an unsigned, wrong-key, tag-only or mismatched image is refused with its own
// error before the driver changes anything, and the front door stays where it was.
func RefusesUnsignedAndWrongKey(t T, s Setup) {
	t.Helper()
	environment := Attach(t, s)
	Deploy(t, s, environment, 1)
	unsigned := s.Trusted.Image(t, s.Repository, Digest(2))
	unsigned.Signature = nil
	mismatched := s.Trusted.Image(t, s.Repository, Digest(1))
	mismatched.Digest = Digest(2)
	tagOnly := s.Trusted.Image(t, s.Repository+":latest", Digest(2))
	tagOnly.Digest = ""
	cases := []struct {
		name  string
		image drivers.ImageRef
		want  error
	}{
		{"an unsigned image", unsigned, imagesig.ErrUnsigned},
		{"an image signed with another key", s.Other.Image(t, s.Repository, Digest(2)), imagesig.ErrWrongKey},
		{"an image named by tag only", tagOnly, imagesig.ErrTagOnly},
		{"a payload naming another digest", mismatched, imagesig.ErrDigestMismatch},
	}
	for _, c := range cases {
		before := s.Changes()
		_, err := s.Driver.Deploy(t.Context(), environment, c.image)
		if !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, err, c.want)
		}
		if got := s.Changes(); got != before || s.Current(environment) != Digest(1) {
			t.Errorf("%s: the driver made %d changes and the front door is on %s, want none and %s", c.name,
				got-before, s.Current(environment), Digest(1))
		}
	}
}

// NoSecretInOutputs runs every method, succeeding and failing, and proves no secret value reaches an error, a log or
// anything sent outward.
func NoSecretInOutputs(t T, s Setup) {
	t.Helper()
	environment := Attach(t, s)
	errs := everyMethod(t, s, environment)
	seen := append(s.Outputs(), errs...)
	for _, secret := range s.Secrets {
		for _, output := range seen {
			if secret != "" && strings.Contains(output, secret) {
				t.Errorf("a secret value reached an output: %q", output)
			}
		}
	}
}

const target = "agent"

func everyMethod(t T, s Setup, environment drivers.EnvironmentRef) []string {
	t.Helper()
	ctx := t.Context()
	unsigned := s.Trusted.Image(t, s.Repository, Digest(9))
	unsigned.Signature = nil
	wake := drivers.Wake{ID: "wake-once", Kind: drivers.WakeOnce, Target: target, At: time.Unix(0, 0).UTC()}
	_, accessErr := s.Driver.VerifyAccess(ctx, s.Credentials)
	_, deployErr := s.Driver.Deploy(ctx, environment, s.Trusted.Image(t, s.Repository, Digest(1)))
	_, refusedErr := s.Driver.Deploy(ctx, environment, unsigned)
	_, healthErr := s.Driver.Health(ctx, environment)
	_, metricsErr := s.Driver.Metrics(ctx, environment)
	_, estimateErr := s.Driver.EstimateCost(ctx, environment, drivers.Scaling{Lanes: 1})
	_, inventoryErr := s.Driver.Inventory(ctx, environment.Location)
	_, removeErr := s.Driver.Remove(ctx, environment)
	all := []error{
		accessErr, deployErr, refusedErr, healthErr, metricsErr, estimateErr, inventoryErr, removeErr,
		s.Driver.ApplyScaling(ctx, environment, drivers.Scaling{Lanes: 1}),
		s.Driver.Wake(ctx, environment), s.Driver.Sleep(ctx, environment),
		s.Driver.Schedule(ctx, environment, wake), s.Driver.Unschedule(ctx, environment, wake.ID),
		s.Driver.Unschedule(ctx, environment, "no-such-wake"),
		s.Driver.Pause(ctx, environment, drivers.Target{Agent: target}),
		s.Driver.Stop(ctx, environment, drivers.Target{Agent: target}),
		s.Driver.EmergencyStop(ctx, environment),
	}
	out := []string{}
	for _, err := range all {
		if err != nil {
			out = append(out, err.Error())
		}
	}
	return out
}
