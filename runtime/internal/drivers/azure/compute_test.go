package azure_test

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/azure"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

func (f *fakeARM) appCalls(method string) []call {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []call{}
	for _, one := range f.calls {
		if one.method == method && strings.Contains(strings.ToLower(one.path), "/containerapps/") &&
			!strings.Contains(one.path, "/revisions") {
			out = append(out, one)
		}
	}
	return out
}

func (h *harness) deploy(t *testing.T, ref drivers.EnvironmentRef, n int) drivers.Release {
	t.Helper()
	release, err := h.driver.Deploy(t.Context(), ref, h.signer.Image(t, "acme.azurecr.io/agent", drivertest.Digest(n)))
	if err != nil {
		t.Fatalf("deploy %d: %v", n, err)
	}
	return release
}

// @obligation AC-43
// @obligation SV-73
func TestAC43ADeployPatchesTheImageByDigestWithTheEtagItReadAndSendsAllTrafficToTheNewRevision(t *testing.T) {
	h, ref := attach(t)
	h.deploy(t, ref, 1)
	patches := h.fake.appCalls(http.MethodPatch)
	if len(patches) != 1 {
		t.Fatalf("a deploy made %d app patches, want one", len(patches))
	}
	patch := patches[0]
	if !strings.Contains(patch.body, "acme.azurecr.io/agent@"+drivertest.Digest(1)) ||
		!strings.Contains(patch.body, `"latestRevision":true`) || patch.ifMatch == "" {
		t.Fatalf("the patch %q with If-Match %q is not the digest, the latest revision and an entity tag", patch.body,
			patch.ifMatch)
	}
	current, err := h.driver.Current(t.Context(), ref)
	if err != nil || current != drivertest.Digest(1) {
		t.Fatalf("the front door is on %q %v, want %s", current, err, drivertest.Digest(1))
	}
}

// @obligation AC-43
// @obligation SV-73
func TestAC43AnUnsignedOrWrongKeyImageIsRefusedBeforeAnyWriteToTheApp(t *testing.T) {
	h, ref := attach(t)
	before := len(h.fake.appCalls(http.MethodPatch))
	unsigned := h.signer.Image(t, "acme.azurecr.io/agent", drivertest.Digest(2))
	unsigned.Signature = nil
	_, unsignedErr := h.driver.Deploy(t.Context(), ref, unsigned)
	_, otherErr := h.driver.Deploy(t.Context(), ref, drivertest.NewSigner(t).Image(t, "acme.azurecr.io/agent",
		drivertest.Digest(2)))
	if !errors.Is(unsignedErr, imagesig.ErrUnsigned) || !errors.Is(otherErr, imagesig.ErrWrongKey) ||
		len(h.fake.appCalls(http.MethodPatch)) != before {
		t.Fatalf("got %v and %v with %d new patches", unsignedErr, otherErr, len(h.fake.appCalls(http.MethodPatch))-before)
	}
}

// @obligation AC-43
// @obligation SV-73
func TestAC43ADeployThatLosesTheRaceToAnotherDeployFailsLoudlyAndChangesNothing(t *testing.T) {
	h, ref := attach(t)
	h.deploy(t, ref, 1)
	app := strings.ToLower(pathOf(ref, "Microsoft.App/containerApps/"+ref.ID))
	h.fake.staleOn = app
	revisions := len(h.fake.revs[app])
	_, err := h.driver.Deploy(t.Context(), ref, h.signer.Image(t, "acme.azurecr.io/agent", drivertest.Digest(2)))
	if !errors.Is(err, azure.ErrConcurrent) || len(h.fake.revs[app]) != revisions {
		t.Fatalf("got %v with %d revisions, want ErrConcurrent and the %d there were", err, len(h.fake.revs[app]), revisions)
	}
	current, _ := h.driver.Current(t.Context(), ref)
	if current != drivertest.Digest(1) {
		t.Fatalf("the front door moved to %s", current)
	}
}

// @obligation AC-43
// @obligation SV-73
func TestAC43ARollbackMovesTrafficToTheNewestPinnedRevisionWithTheEtagAndDeletesNothing(t *testing.T) {
	h, ref := attach(t)
	h.deploy(t, ref, 1)
	h.pin(drivertest.Digest(1), true)
	h.deploy(t, ref, 2)
	back, err := h.driver.Rollback(t.Context(), ref)
	if err != nil || back.Digest != drivertest.Digest(1) {
		t.Fatalf("rolled back to %q %v, want %s", back.Digest, err, drivertest.Digest(1))
	}
	last := h.fake.appCalls(http.MethodPatch)
	move := last[len(last)-1]
	named := strings.Contains(move.body, `"revisionName":"`) && strings.Contains(move.body, `"weight":100`)
	if move.ifMatch == "" || !named {
		t.Fatalf("the traffic move %q with If-Match %q does not name a revision and an entity tag", move.body, move.ifMatch)
	}
	if current, _ := h.driver.Current(t.Context(), ref); current != drivertest.Digest(1) || len(h.fake.deleted) != 0 {
		t.Fatalf("the front door is on %s and %v was deleted", current, h.fake.deleted)
	}
}

// @obligation AC-43
// @obligation SV-73
func TestAC43ARollbackWithNothingPinnedIsRefusedNamingTheRecovery(t *testing.T) {
	h, ref := attach(t)
	h.deploy(t, ref, 1)
	h.deploy(t, ref, 2)
	_, err := h.driver.Rollback(t.Context(), ref)
	if !errors.Is(err, azure.ErrNothingKept) || !errors.Is(err, drivers.ErrNotSupported) ||
		!strings.Contains(err.Error(), azure.Recovery) {
		t.Fatalf("got %v", err)
	}
}

// @obligation AC-43
// @obligation SV-73
func TestAC43ADeployKeepsAPinnedRevisionRunnableAndDeactivatesTheOthersWithoutDeletingAny(t *testing.T) {
	h, ref := attach(t)
	h.deploy(t, ref, 1)
	h.pin(drivertest.Digest(1), true)
	h.deploy(t, ref, 2)
	third := h.deploy(t, ref, 3)
	if !slices.Equal(third.Kept, []string{drivertest.Digest(1)}) {
		t.Fatalf("release 3 kept %v, want only the pinned %s", third.Kept, drivertest.Digest(1))
	}
	app := strings.ToLower(pathOf(ref, "Microsoft.App/containerApps/"+ref.ID))
	active := map[string]bool{}
	for _, one := range h.fake.revs[app] {
		active[one.image[strings.Index(one.image, "@")+1:]] = one.active
	}
	runnable := active[drivertest.Digest(1)] && !active[drivertest.Digest(2)] && active[drivertest.Digest(3)]
	if !runnable || len(h.fake.deleted) != 0 {
		t.Fatalf("active revisions %v and deleted %v", active, h.fake.deleted)
	}
}

// @obligation AC-43
// @obligation SV-73
func TestAC43RollbackToActivatesADeactivatedRevisionByDigestAndAnUnheldDigestIsRefused(t *testing.T) {
	h, ref := attach(t)
	h.deploy(t, ref, 1)
	h.deploy(t, ref, 2)
	h.deploy(t, ref, 3)
	back, err := h.driver.RollbackTo(t.Context(), ref, drivertest.Digest(1))
	if err != nil || back.Digest != drivertest.Digest(1) {
		t.Fatalf("got %+v %v", back, err)
	}
	patches := len(h.fake.appCalls(http.MethodPatch))
	again, err := h.driver.RollbackTo(t.Context(), ref, drivertest.Digest(1))
	if err != nil || again.Digest != back.Digest ||
		len(h.fake.appCalls(http.MethodPatch)) != patches {
		t.Fatalf("a rerun gave %+v %v and %d more patches", again, err, len(h.fake.appCalls(http.MethodPatch))-patches)
	}
	for _, digest := range []string{"", drivertest.Digest(9)} {
		if _, err := h.driver.RollbackTo(t.Context(), ref, digest); !errors.Is(err, azure.ErrNotHeld) {
			t.Errorf("digest %q: got %v, want ErrNotHeld", digest, err)
		}
	}
}

// @obligation AC-43
// @obligation SV-73
func TestAC43ScalingSetsTheMostAndFewestReplicasAndTheMemoryOnTheServingImage(t *testing.T) {
	h, ref := attach(t)
	h.deploy(t, ref, 1)
	if err := h.driver.ApplyScaling(t.Context(), ref, drivers.Scaling{Lanes: 5, Reserved: 1, MemoryMB: 1536}); err != nil {
		t.Fatal(err)
	}
	patches := h.fake.appCalls(http.MethodPatch)
	body := patches[len(patches)-1].body
	wanted := []string{`"maxReplicas":5`, `"minReplicas":1`, `"memory":"1.5Gi"`, `"cpu":0.75`, drivertest.Digest(1)}
	for _, want := range wanted {
		if !strings.Contains(body, want) {
			t.Errorf("the scaling patch lacks %s: %s", want, body)
		}
	}
	for _, bad := range []drivers.Scaling{{Lanes: -1}, {Lanes: 2, Reserved: 3}, {MemoryMB: 9000}, {Lanes: 9}} {
		if err := h.driver.ApplyScaling(t.Context(), ref, bad); !errors.Is(err, azure.ErrScaling) {
			t.Errorf("%+v: got %v, want ErrScaling", bad, err)
		}
	}
}
