package digitalocean_test

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/digitalocean"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
)

// @obligation SV-93
// @obligation AC-54
func TestRollbackValidatesThenUsesTheRollbackEndpointWithSkipPin(t *testing.T) {
	h, s, environment := attached(t)
	first := drivertest.Deploy(t, s, environment, 1)
	h.pin(first.Digest, true)
	drivertest.Deploy(t, s, environment, 2)
	before := len(h.fake.sent)
	back, err := h.driver.Rollback(t.Context(), environment)
	if err != nil || back.Digest != first.Digest {
		t.Fatalf("got %v, %v, want %s", back, err, first.Digest)
	}
	calls := h.fake.sent[before:]
	var posts []string
	for _, one := range calls {
		if one.method == http.MethodPost {
			posts = append(posts, one.path[strings.LastIndex(one.path, "/rollback"):])
			if !strings.Contains(string(one.body), `"skip_pin":true`) {
				t.Fatalf("the body %s must set skip_pin", one.body)
			}
		}
	}
	if len(posts) != 2 || posts[0] != "/rollback/validate" || posts[1] != "/rollback" {
		t.Fatalf("the posts were %v, want validate then rollback", posts)
	}
	if current, _ := h.driver.Current(t.Context(), environment); current != first.Digest {
		t.Fatalf("the app runs %s, want %s", current, first.Digest)
	}
}

// @obligation SV-93
// @obligation AC-54
func TestRollbackToRefusesADigestBeyondTheNewestTenSuccessfulDeployments(t *testing.T) {
	h, s, environment := attached(t)
	first := drivertest.Deploy(t, s, environment, 1)
	for n := 2; n <= 12; n++ {
		drivertest.Deploy(t, s, environment, n)
	}
	before := h.changes()
	_, err := h.driver.RollbackTo(t.Context(), environment, first.Digest)
	if !errors.Is(err, digitalocean.ErrBeyondKept) || !strings.Contains(err.Error(), "newest 10") {
		t.Fatalf("got %v, want ErrBeyondKept naming the ten", err)
	}
	if h.changes() != before {
		t.Fatal("a refused rollback changed something")
	}
	h.pin(first.Digest, true)
	if _, err := h.driver.Rollback(t.Context(), environment); !errors.Is(err, digitalocean.ErrNothingKept) {
		t.Fatalf("got %v, want ErrNothingKept for a pinned release past the kept ten", err)
	}
	if !errors.Is(digitalocean.ErrNothingKept, drivers.ErrNotSupported) {
		t.Fatal("the refusal must say not supported")
	}
}

func TestRollbackToMovesToADigestInTheWindowAndDoesNothingWhenItAlreadyRuns(t *testing.T) {
	h, s, environment := attached(t)
	first := drivertest.Deploy(t, s, environment, 1)
	drivertest.Deploy(t, s, environment, 2)
	if _, err := h.driver.RollbackTo(t.Context(), environment, first.Digest); err != nil {
		t.Fatal(err)
	}
	before := h.changes()
	release, err := h.driver.RollbackTo(t.Context(), environment, first.Digest)
	if err != nil || release.Digest != first.Digest || h.changes() != before {
		t.Fatalf("a repeat gave %v, %v with %d changes", release, err, h.changes()-before)
	}
	if _, err := h.driver.RollbackTo(t.Context(), environment, ""); !errors.Is(err, digitalocean.ErrBeyondKept) {
		t.Fatalf("an empty digest gave %v", err)
	}
}

func TestRollbackNamesTheConditionCodeWhenDigitalOceanRefusesIt(t *testing.T) {
	h, s, environment := attached(t)
	first := drivertest.Deploy(t, s, environment, 1)
	drivertest.Deploy(t, s, environment, 2)
	h.fake.refuseRollback = true
	_, err := h.driver.RollbackTo(t.Context(), environment, first.Digest)
	if !errors.Is(err, digitalocean.ErrRollbackInvalid) || !strings.Contains(err.Error(), "exceeded_revision_limit") {
		t.Fatalf("got %v, want the refusal with its code", err)
	}
	if h.fake.count(http.MethodPost, "/v2/apps/"+h.fake.apps[0].id+"/rollback") != 1 {
		t.Fatal("a refused validation must not be followed by a rollback")
	}
}

func TestRollbackRefusesWhenNoEnvironmentIsAttached(t *testing.T) {
	h, _, environment := attached(t)
	h.fake.apps = nil
	if _, err := h.driver.Rollback(t.Context(), environment); !errors.Is(err, digitalocean.ErrNotFound) {
		t.Fatalf("got %v", err)
	}
	if _, err := h.driver.RollbackTo(t.Context(), environment, "x"); !errors.Is(err, digitalocean.ErrNotFound) {
		t.Fatalf("got %v", err)
	}
	if _, err := h.driver.Current(t.Context(), environment); !errors.Is(err, digitalocean.ErrNotFound) {
		t.Fatalf("got %v", err)
	}
}
