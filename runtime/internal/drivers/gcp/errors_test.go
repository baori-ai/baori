package gcp_test

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/drivers/gcp"
	"github.com/baori-ai/baori/runtime/internal/drivers/rest"
)

func TestAC49AnAttachStopsAtTheFirstRefusedCallWithTheRefusalAndNoSecret(t *testing.T) {
	prefix := "/v1/projects/" + project
	for _, match := range []string{
		"GET " + prefix + "/locations/" + region + "/repositories/", "POST " + prefix + "/instances",
		"/users", "POST /v2/projects/" + project + "/locations/" + region + "/services",
		"GET /v2/projects/" + project + "/locations/" + region + "/services/", "POST /v2/projects/" + project +
			"/locations/" + region + "/jobs", "POST " + prefix + "/locations/" + region + "/jobs",
	} {
		h := newHarness(t, drivertest.NewSigner(t))
		h.fake.failOn(match, http.StatusForbidden)
		_, err := tryAttach(t, h.setup(t, h.trusted))
		if !rest.IsStatus(err, http.StatusForbidden) || strings.Contains(err.Error(), "secret-looking") {
			t.Errorf("a 403 on %q gave %v, want the refusal without the provider's message", match, err)
		}
	}
}

func TestAC49AnOperationWithNoNameOrAnErrorEndsTheCallRefusedWithoutItsMessage(t *testing.T) {
	for name, change := range map[string]func(*fakeGoogle){
		"no name": func(f *fakeGoogle) { f.noOpName = true }, "a SQL error": func(f *fakeGoogle) { f.sqlFails = true },
		"a Cloud Run error": func(f *fakeGoogle) { f.opError = true },
	} {
		h := newHarness(t, drivertest.NewSigner(t))
		change(h.fake)
		_, err := tryAttach(t, h.setup(t, h.trusted))
		if err == nil || strings.Contains(err.Error(), "secret-looking") {
			t.Errorf("%s: attach gave %v, want a refusal without the message", name, err)
		}
	}
}

func TestAC49AnAttachWithNoBaseImageOrTagsTooLongForTheSchedulerIsRefusedWithTheFix(t *testing.T) {
	h := newHarnessWith(t, drivertest.NewSigner(t), func(cfg *gcp.Config) { cfg.BaseImage = "" })
	if _, err := tryAttach(t, h.setup(t, h.trusted)); !errors.Is(err, gcp.ErrNoBaseImage) {
		t.Errorf("got %v, want ErrNoBaseImage", err)
	}
	long := newHarness(t, drivertest.NewSigner(t))
	s := long.setup(t, long.trusted)
	s.Environment.Tags = map[string]string{"notes": strings.Repeat("a", 60), "more": strings.Repeat("b", 60)}
	for i := range 6 {
		s.Environment.Tags[strings.Repeat("k", i+1)] = strings.Repeat("c", 60)
	}
	if _, err := tryAttach(t, s); !errors.Is(err, gcp.ErrTags) {
		t.Errorf("got %v, want ErrTags", err)
	}
}

func TestAC49EveryMethodRefusesAnEnvironmentOrLocationItDidNotAttach(t *testing.T) {
	h, ref := ready(t)
	bad := drivers.EnvironmentRef{Location: ref.Location, ID: "other-1"}
	badPlace := drivers.EnvironmentRef{Location: drivers.LocationRef{ID: "x"}, ID: ref.ID}
	ctx := t.Context()
	for _, one := range []drivers.EnvironmentRef{bad, badPlace} {
		_, deploy := h.driver.Deploy(ctx, one, h.trusted.Image(t, repository, drivertest.Digest(1)))
		_, health := h.driver.Health(ctx, one)
		_, metrics := h.driver.Metrics(ctx, one)
		_, current := h.driver.Current(ctx, one)
		_, rollback := h.driver.Rollback(ctx, one)
		_, rollbackTo := h.driver.RollbackTo(ctx, one, drivertest.Digest(1))
		_, remove := h.driver.Remove(ctx, one)
		_, attach := h.driver.AttachEnvironment(ctx, one.Location, drivers.Environment{})
		for name, err := range map[string]error{
			"Deploy": deploy, "Health": health, "Metrics": metrics, "Current": current, "Rollback": rollback,
			"RollbackTo": rollbackTo, "Remove": remove, "Wake": h.driver.Wake(ctx, one), "Sleep": h.driver.Sleep(ctx, one),
			"EmergencyStop": h.driver.EmergencyStop(ctx, one), "Scaling": h.driver.ApplyScaling(ctx, one, drivers.Scaling{}),
		} {
			if !errors.Is(err, gcp.ErrLocation) {
				t.Errorf("%s of %v gave %v, want ErrLocation", name, one, err)
			}
		}
		if one == badPlace && !errors.Is(attach, gcp.ErrLocation) {
			t.Errorf("AttachEnvironment gave %v, want ErrLocation", attach)
		}
	}
}

func TestAC49ReadsThatTheServiceOrItsRevisionsRefuseGiveTheRefusalFromEveryMethodThatNeedsThem(t *testing.T) {
	h, ref := ready(t)
	h.deploy(t, ref, 1)
	h.pin(drivertest.Digest(1), true)
	h.deploy(t, ref, 2)
	ctx := t.Context()
	image := h.trusted.Image(t, repository, drivertest.Digest(3))
	revisionReads := func() map[string]error {
		_, current := h.driver.Current(ctx, ref)
		_, rollback := h.driver.Rollback(ctx, ref)
		_, rollbackTo := h.driver.RollbackTo(ctx, ref, drivertest.Digest(1))
		_, deploy := h.driver.Deploy(ctx, ref, image)
		return map[string]error{"Current": current, "Rollback": rollback, "RollbackTo": rollbackTo, "Deploy": deploy}
	}
	serviceReads := func() map[string]error {
		_, remove := h.driver.Remove(ctx, ref)
		return map[string]error{
			"Remove": remove, "Sleep": h.driver.Sleep(ctx, ref), "Wake": h.driver.Wake(ctx, ref),
			"Scaling": h.driver.ApplyScaling(ctx, ref, drivers.Scaling{}),
		}
	}
	h.fake.failOn("/revisions", http.StatusForbidden)
	for name, err := range revisionReads() {
		if !rest.IsStatus(err, http.StatusForbidden) {
			t.Errorf("a 403 on the revisions: %s gave %v, want the refusal", name, err)
		}
	}
	delete(h.fake.failures, "/revisions")
	h.fake.failOn("GET /v2/", http.StatusForbidden)
	for name, err := range mergeErrors(revisionReads(), serviceReads()) {
		if !rest.IsStatus(err, http.StatusForbidden) {
			t.Errorf("a 403 on the service: %s gave %v, want the refusal", name, err)
		}
	}
}

func mergeErrors(maps ...map[string]error) map[string]error {
	out := map[string]error{}
	for _, one := range maps {
		for key, value := range one {
			out[key] = value
		}
	}
	return out
}

func TestAC49AFailingPinnedLookupFailsTheDeployAndTheRollback(t *testing.T) {
	broken := errors.New("pins unavailable")
	h := newHarnessWith(t, drivertest.NewSigner(t), func(cfg *gcp.Config) {
		cfg.Pinned = func(context.Context, drivers.EnvironmentRef) ([]string, error) { return nil, broken }
	})
	ref := h.attach(t)
	image := h.trusted.Image(t, repository, drivertest.Digest(1))
	if _, err := h.driver.Deploy(t.Context(), ref, image); !errors.Is(err, broken) {
		t.Errorf("Deploy gave %v, want the pinned lookup failure", err)
	}
	if _, err := h.driver.Rollback(t.Context(), ref); !errors.Is(err, broken) {
		t.Errorf("Rollback gave %v, want the pinned lookup failure", err)
	}
}

func TestAC49WithNoProjectInTheKeyOrTheConfigTheAccessCheckAndAttachSayWhatToSet(t *testing.T) {
	h := newHarnessWith(t, drivertest.NewSigner(t), func(cfg *gcp.Config) {
		cfg.Env = envOf(cfg.Env(gcp.EndpointKey), `{fieldEmail:"a@b",fieldPrivate:"x"}`)
	})
	if _, err := h.driver.VerifyAccess(t.Context(), drivers.Credentials{}); err == nil ||
		!strings.Contains(err.Error(), "project") {
		t.Errorf("got %v, want the project named as the fix", err)
	}
	location := drivers.LocationRef{ID: project + ":" + region}
	if _, err := h.driver.AttachEnvironment(t.Context(), location, drivers.Environment{}); err == nil {
		t.Errorf("attach with no usable key succeeded")
	}
}

func TestAC49ADriverWithNoClockUsesTheSystemClockAndARevisionWithNoDigestHasNone(t *testing.T) {
	h := newHarnessWith(t, drivertest.NewSigner(t), func(cfg *gcp.Config) { cfg.Clock = nil })
	h.fake.instant = true
	ref := h.attach(t)
	if got, err := h.driver.Health(t.Context(), ref); err != nil || got.LastSeen.IsZero() {
		t.Errorf("Health gave %+v and %v, want a last seen time", got, err)
	}
	h.fake.edit(func(f *fakeGoogle) {
		for _, one := range f.revisions[serviceName(ref)] {
			one["containers"] = []any{doc{"image": "plain-tag-only"}}
		}
		delete(f.services[serviceName(ref)]["template"].(doc), "containers")
	})
	if got, _ := h.driver.Current(t.Context(), ref); got != "" {
		t.Errorf("Current gave %q for a revision with no digest, want none", got)
	}
	if err := h.driver.ApplyScaling(t.Context(), ref, drivers.Scaling{Lanes: 2}); err != nil {
		t.Errorf("scaling a service with no container listed gave %v", err)
	}
}

func TestAC50TheRegistryAuthLogsRedacted(t *testing.T) {
	h := newHarness(t, drivertest.NewSigner(t))
	auth, _ := h.driver.RegistryLogin(t.Context(), region)
	var written strings.Builder
	slog.New(slog.NewTextHandler(&written, nil)).Info("login", "auth", auth)
	if strings.Contains(written.String(), accessToken) || !strings.Contains(written.String(), "[redacted]") {
		t.Errorf("the log line is %q, want the token redacted", written.String())
	}
}
