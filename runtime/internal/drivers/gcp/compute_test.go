package gcp_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/drivers/gcp"
	"github.com/baori-ai/baori/runtime/internal/drivers/rest"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

func serviceName(ref drivers.EnvironmentRef) string {
	return "projects/" + project + "/locations/" + region + "/services/" + ref.ID
}

func (f *fakeGoogle) service(ref drivers.EnvironmentRef) doc {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.services[serviceName(ref)]
}

func (f *fakeGoogle) patches() []sentRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []sentRequest{}
	for _, one := range f.requests {
		if one.method == http.MethodPatch && strings.Contains(one.path, "/services/") {
			out = append(out, one)
		}
	}
	return out
}

func imageOf(service doc) string {
	return service["template"].(doc)["containers"].([]any)[0].(doc)["image"].(string)
}

func allRequests(sentRequest) bool { return true }

// @obligation SV-83
// @obligation AC-49
func TestAC49ADeployToCloudRunIsByDigestAfterTheSignatureCheckAndPollsTheOperationToTheEnd(t *testing.T) {
	h, ref := ready(t)
	before := h.fake.count(allRequests)
	unsigned := h.trusted.Image(t, repository, drivertest.Digest(1))
	unsigned.Signature = nil
	if _, err := h.driver.Deploy(t.Context(), ref, unsigned); !errors.Is(err, imagesig.ErrUnsigned) ||
		h.fake.count(allRequests) != before {
		t.Fatalf("an unsigned image gave %v after %d requests, want ErrUnsigned and none", err,
			h.fake.count(allRequests)-before)
	}
	release := h.deploy(t, ref, 1)
	service := h.fake.service(ref)
	if release.Digest != drivertest.Digest(1) || imageOf(service) != repository+"@"+drivertest.Digest(1) {
		t.Errorf("the release is %v and the service runs %q, want the image by digest", release, imageOf(service))
	}
	last := h.fake.lastOpPolls()
	if last < 2 {
		t.Errorf("the last operation was read %d times, want it polled until done", last)
	}
}

// @obligation AC-49
func TestAC49ADeployPatchesWithTheEtagItReadAndRetriesWhenAnotherWriterWon(t *testing.T) {
	h, ref := ready(t)
	h.fake.failTimes("PATCH /v2/", http.StatusConflict, 1)
	h.deploy(t, ref, 1)
	patches := h.fake.patches()
	if len(patches) != 2 {
		t.Fatalf("there were %d patches, want the refused one and one retry", len(patches))
	}
	var sent struct {
		Etag string `json:"etag"`
	}
	_ = json.Unmarshal(patches[1].body, &sent)
	if !strings.HasPrefix(sent.Etag, "etag-") {
		t.Errorf("the retry sent the etag %q, want the one read, which the service accepted", sent.Etag)
	}
}

func TestAC49AChangeThatKeepsLosingGivesErrConflictAndOtherRefusalsPassThrough(t *testing.T) {
	h, ref := ready(t)
	h.fake.failOn("PATCH /v2/", http.StatusConflict)
	_, err := h.driver.Deploy(t.Context(), ref, h.trusted.Image(t, repository, drivertest.Digest(1)))
	if !errors.Is(err, gcp.ErrConflict) {
		t.Errorf("got %v, want ErrConflict", err)
	}
	h.fake.failOn("PATCH /v2/", http.StatusForbidden)
	_, err = h.driver.Deploy(t.Context(), ref, h.trusted.Image(t, repository, drivertest.Digest(1)))
	if !rest.IsStatus(err, http.StatusForbidden) {
		t.Errorf("got %v, want the 403 refusal", err)
	}
}

func TestAC49AnOperationThatEndsWithAnErrorIsRefusedWithoutItsMessage(t *testing.T) {
	h, ref := ready(t)
	h.fake.opError = true
	_, err := h.driver.Deploy(t.Context(), ref, h.trusted.Image(t, repository, drivertest.Digest(1)))
	var failed *rest.OperationError
	if !errors.As(err, &failed) || strings.Contains(err.Error(), "secret-looking") {
		t.Errorf("got %v, want an operation error without the provider's message", err)
	}
}

// @obligation AC-49
func TestAC49ARollbackSendsTrafficToTheNewestKeptRevisionAndAFreshDeployTakesItBack(t *testing.T) {
	h, ref := ready(t)
	h.deploy(t, ref, 1)
	h.pin(drivertest.Digest(1), true)
	second := h.deploy(t, ref, 2)
	if len(second.Kept) != 1 || second.Kept[0] != drivertest.Digest(1) {
		t.Fatalf("release 2 kept %v, want the pinned release 1", second.Kept)
	}
	back, err := h.driver.Rollback(t.Context(), ref)
	if err != nil || back.Digest != drivertest.Digest(1) {
		t.Fatalf("Rollback gave %v and %v, want release 1", back, err)
	}
	traffic := h.fake.service(ref)["traffic"].([]any)[0].(doc)
	if traffic["type"] != "TRAFFIC_TARGET_ALLOCATION_TYPE_REVISION" || traffic["percent"] != 100.0 {
		t.Errorf("the traffic is %v, want the whole of it on one revision", traffic)
	}
	current, _ := h.driver.Current(t.Context(), ref)
	if current != drivertest.Digest(1) || len(h.fake.revisionsOf(ref)) != 3 {
		t.Errorf("the service serves %s over %d revisions, want release 1 over the base and both releases kept", current,
			len(h.fake.revisionsOf(ref)))
	}
	h.pin(drivertest.Digest(1), false)
	h.deploy(t, ref, 3)
	if again, _ := h.driver.Current(t.Context(), ref); again != drivertest.Digest(3) {
		t.Errorf("after a new deploy the service serves %s, want release 3", again)
	}
}

func TestAC49ARollbackWithNothingPinnedIsRefusedNamingTheWayBack(t *testing.T) {
	h, ref := ready(t)
	h.deploy(t, ref, 1)
	h.deploy(t, ref, 2)
	_, err := h.driver.Rollback(t.Context(), ref)
	if !errors.Is(err, gcp.ErrNothingKept) || !errors.Is(err, drivers.ErrNotSupported) ||
		!strings.Contains(err.Error(), gcp.Recovery) {
		t.Errorf("got %v, want ErrNothingKept with the recovery sentence", err)
	}
}

func TestAC49ARollbackToMovesTrafficToTheKeptDigestAndChangesNothingWhenItIsThere(t *testing.T) {
	h, ref := ready(t)
	h.deploy(t, ref, 1)
	h.deploy(t, ref, 2)
	moved, err := h.driver.RollbackTo(t.Context(), ref, drivertest.Digest(1))
	if err != nil || moved.Digest != drivertest.Digest(1) {
		t.Fatalf("RollbackTo gave %v and %v, want release 1", moved, err)
	}
	patched := len(h.fake.patches())
	_, err = h.driver.RollbackTo(t.Context(), ref, drivertest.Digest(1))
	if err != nil || len(h.fake.patches()) != patched {
		t.Errorf("a second RollbackTo gave %v and made %d more patches, want none", err, len(h.fake.patches())-patched)
	}
	for _, digest := range []string{drivertest.Digest(9), ""} {
		if _, err := h.driver.RollbackTo(t.Context(), ref, digest); !errors.Is(err, gcp.ErrNotHeld) {
			t.Errorf("RollbackTo %q gave %v, want ErrNotHeld", digest, err)
		}
	}
}

func TestAC49ScalingSetsTheCopiesAndMemoryAndRefusesWhatItWillNotApply(t *testing.T) {
	h, ref := ready(t)
	scaling := drivers.Scaling{Lanes: 5, Reserved: 2, MemoryMB: 2048}
	if err := h.driver.ApplyScaling(t.Context(), ref, scaling); err != nil {
		t.Fatalf("ApplyScaling: %v", err)
	}
	template := h.fake.service(ref)["template"].(doc)
	limits := template["containers"].([]any)[0].(doc)["resources"].(doc)["limits"].(doc)
	counts := template["scaling"].(doc)
	if counts["minInstanceCount"] != 2.0 || counts["maxInstanceCount"] != 5.0 || limits["memory"] != "2048Mi" {
		t.Errorf("the template has scaling %v and limits %v, want 2 to 5 copies and 2048Mi", counts, limits)
	}
	if err := h.driver.ApplyScaling(t.Context(), ref, drivers.Scaling{}); err != nil ||
		h.fake.service(ref)["template"].(doc)["scaling"].(doc)["maxInstanceCount"] != 5.0 {
		t.Errorf("a zero scaling gave %v, want the cap left as it was and the warm copies let go", err)
	}
	for _, bad := range []drivers.Scaling{{Lanes: -1}, {Reserved: -1}, {MemoryMB: -1}, {Lanes: 1, Reserved: 2}} {
		if err := h.driver.ApplyScaling(t.Context(), ref, bad); !errors.Is(err, gcp.ErrScaling) {
			t.Errorf("%+v gave %v, want ErrScaling", bad, err)
		}
	}
}
