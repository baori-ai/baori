package driver_test

import (
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
)

// publish gives the environment's function so many versions in all, one for each digest number.
func (r limitRig) publish(all int) {
	r.fake.mu.Lock()
	defer r.fake.mu.Unlock()
	held := r.fake.functions[r.ref.ID]
	for n := len(held.versions) + 1; n <= all; n++ {
		held.publish(map[string]any{fieldWords: drivertest.Digest(n)})
	}
}

// needs reads what needs each image, by its digest.
func (r limitRig) needs(t *testing.T, approved []string) map[string]string {
	t.Helper()
	images, err := r.d.Images(t.Context(), r.ref, approved)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]string{}
	for _, one := range images {
		found[one.Digest] = one.Needed
	}
	return found
}

func (r limitRig) free(t *testing.T, approved []string) []string {
	t.Helper()
	free := []string{}
	for digest, needed := range r.needs(t, approved) {
		if needed == "" {
			free = append(free, digest)
		}
	}
	slices.Sort(free)
	return free
}

// AC-108: only an image that nothing live, no waiting run and no rollback needs is safe to delete, and none is once a
// read failed or a run names no release.
//
// @obligation AC-108
func TestAC108OnlyAnImageNothingNeedsIsSafeAndNoneOnceSomethingIsUnknown(t *testing.T) {
	stop := newStopRig(t, -1)
	r := limitRig{stopRig: stop, d: asked(t, stop, stop.harness)}
	r.publish(14)
	waitingOn(t, r.stopRig, "run_waits", drivertest.Digest(2))
	approved := []string{drivertest.Digest(3)}
	needs := r.needs(t, approved)
	for n, want := range map[int]string{
		1: drivers.NeededLive, 2: drivers.NeededRun, 3: drivers.NeededRollback, 4: "", 5: drivers.NeededRollback,
		14: drivers.NeededRollback,
	} {
		if got, listed := needs[drivertest.Digest(n)]; !listed || got != want {
			t.Errorf("AC-108 image %d is needed by %q, want %q", n, got, want)
		}
	}
	if free := r.free(t, approved); !slices.Equal(free, []string{drivertest.Digest(4)}) || len(needs) != 14 {
		t.Fatalf("AC-108 safe to delete: %v of %d", free, len(needs))
	}
	if r.needs(t, nil)[drivertest.Digest(4)] != drivers.NeededUnknown {
		t.Error("AC-108 with no approved releases read an image is called safe")
	}
	waitingOn(t, r.stopRig, "run_unrecorded", "")
	if free := r.free(t, approved); len(free) != 0 {
		t.Errorf("AC-108 with a run that names no release %v are called safe", free)
	}
	r.fake.invoked = func([]byte) (int, any) { return http.StatusBadRequest, errorCode("Unhandled") }
	if free := r.free(t, approved); len(free) != 0 {
		t.Errorf("AC-108 with a guard that cannot answer %v are called safe", free)
	}
	if _, err := r.d.Images(t.Context(), drivers.EnvironmentRef{}, approved); err == nil {
		t.Error("AC-108 the images of no environment were listed")
	}
}

// AC-109: the report reads the function and its guard alone. It asks the registry nothing and writes nothing.
//
// @obligation AC-109
func TestAC109TheImageReportWritesNothingAndNeverReachesTheRegistry(t *testing.T) {
	stop := newStopRig(t, -1)
	r := limitRig{stopRig: stop, d: asked(t, stop, stop.harness)}
	before := len(r.fake.functions[r.ref.ID].versions)
	r.fake.mu.Lock()
	seen := maps.Clone(r.fake.calls)
	r.fake.mu.Unlock()
	r.needs(t, []string{})
	r.fake.mu.Lock()
	defer r.fake.mu.Unlock()
	made := 0
	for call, times := range r.fake.calls {
		if times == seen[call] {
			continue
		}
		made++
		if !strings.HasPrefix(call, "GET ") && call != opInvoke {
			t.Errorf("AC-109 the report called %s", call)
		}
	}
	if made == 0 || len(r.fake.functions[r.ref.ID].versions) != before {
		t.Fatalf("AC-109 the report made %d calls", made)
	}
}

// @obligation AC-108
func TestAC108AFunctionThatCannotBeReadGivesNoReport(t *testing.T) {
	fake, h, ref := deployed(t)
	for _, call := range []string{opVersions, "GET 2015-03-31 functions aliases"} {
		fake.answers[call] = []int{http.StatusForbidden}
		if images, err := h.driver.Images(t.Context(), ref, []string{}); err == nil {
			t.Errorf("AC-108 a refused %s gave %v", call, images)
		}
	}
}
