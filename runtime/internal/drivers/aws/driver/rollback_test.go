package driver_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/pins"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// asked is the driver of a customer's gate or laptop: nobody gives it pins, so it asks the environment's guard.
func asked(t *testing.T, r *stopRig, h *harness) *driver.Driver {
	t.Helper()
	made, err := driver.New(driver.Config{
		Env: env(r.fake.url), Credentials: drivers.Credentials{Source: source}, Key: h.trusted.Public(),
		HTTP: &http.Client{Transport: h.recorder, Timeout: time.Minute},
	})
	if err != nil {
		t.Fatal(err)
	}
	return made
}

func waitingOn(t *testing.T, r *stopRig, id, digest string) {
	t.Helper()
	run := store.Run{
		ID: id, Status: store.RunParked, Created: noon(), Input: map[string]any{"to": "Ada Example"},
		Origin: store.Origin{ReleaseDigest: digest, FunctionVersion: "1", SchemaVersion: 14},
	}
	if err := r.kept.CreateRun(run); err != nil {
		t.Fatal(err)
	}
}

// @obligation AC-102
func TestAC102ARollbackGoesToTheNamedReleaseAndNeverToOneARunPins(t *testing.T) {
	r := newStopRig(t, -1)
	h := r.harness
	ctx := context.Background()
	for _, n := range []int{2, 3} {
		drivertest.Deploy(t, h.setup(t, h.trusted, company), r.ref, n)
	}
	waitingOn(t, r, "run_1", drivertest.Digest(2))
	d := asked(t, r, h)
	if _, err := d.RollbackTo(ctx, r.ref, ""); !errors.Is(err, driver.ErrNotHeld) {
		t.Fatalf("AC-102 a rollback with no name gave %v", err)
	}
	if now, _ := d.Current(ctx, r.ref); now != drivertest.Digest(3) {
		t.Fatalf("AC-102 a rollback with no name moved the environment to %s", now)
	}
	if got, err := d.RollbackTo(ctx, r.ref, drivertest.Digest(1)); err != nil || got.Digest != drivertest.Digest(1) {
		t.Fatalf("AC-102 a rollback to a named release gave %+v, %v", got, err)
	}
	if now, _ := d.Current(ctx, r.ref); now != drivertest.Digest(1) {
		t.Fatalf("AC-102 the environment is on %s, want the named release", now)
	}
}

// @obligation AC-100
func TestAC100TheReleaseIsInTheSettingsOfEachVersionBeforeItIsPublished(t *testing.T) {
	fake, h, ref := deployed(t)
	held := fake.functions[ref.ID]
	before, _ := held.config["Environment"].(map[string]any)["Variables"].(map[string]any)
	drivertest.Deploy(t, h.setup(t, h.trusted, company), ref, 2)
	for i, settings := range held.settings {
		variables, _ := settings.(map[string]any)["Variables"].(map[string]any)
		if variables["BAORI_RELEASE_DIGEST"] != drivertest.Digest(i+1) || len(variables) != len(before) || len(before) < 2 {
			t.Errorf("AC-100 version %d was published with %d settings and the release %v", i+1, len(variables),
				variables["BAORI_RELEASE_DIGEST"])
		}
	}
	fake.answers["PUT 2015-03-31 functions configuration"] = []int{http.StatusForbidden}
	image := h.trusted.Image(t, "registry.example/acme/agent", drivertest.Digest(3))
	if _, err := h.driver.Deploy(context.Background(), ref, image); err == nil || len(held.versions) != 2 {
		t.Errorf("AC-100 a version was published without its release: %v, %d versions", err, len(held.versions))
	}
}

// @obligation AC-101
func TestAC101ThePinsComeFromTheEnvironmentsOwnGuardAndHoldNoRun(t *testing.T) {
	r := newStopRig(t, -1)
	d := asked(t, r, r.harness)
	waitingOn(t, r, "run_1", drivertest.Digest(1))
	got, err := d.ReadPins(context.Background(), r.ref)
	if err != nil || len(got.Releases) != 1 || string(got.Releases[0].ReleaseDigest) != drivertest.Digest(1) ||
		got.Releases[0].Runs != 1 || got.Unrecorded != nil {
		t.Fatalf("AC-101 the pins are %+v, %v", got, err)
	}
	var waiting *drivers.RunsWaitingError
	if _, err := d.Remove(context.Background(), r.ref); !errors.As(err, &waiting) || waiting.Runs != 1 ||
		!strings.Contains(err.Error(), "2026-") {
		t.Fatalf("AC-101 a remove under a waiting run gave %v", err)
	}
}

// @obligation AC-101
func TestAC101AGuardThatSaysNothingOfItsRunsIsNoAnswerAndNothingLiveIsNoRun(t *testing.T) {
	r := newStopRig(t, -1)
	d := asked(t, r, r.harness)
	r.fake.invoked = func([]byte) (int, any) { return http.StatusOK, map[string]any{"control": "pinned_runs.read"} }
	if _, err := d.ReadPins(context.Background(), r.ref); !errors.Is(err, pins.ErrUnread) {
		t.Fatalf("AC-101 an answer with no pins read as %v", err)
	}
	r.fake.functions[r.ref.ID].alias = ""
	if got, err := d.ReadPins(context.Background(), r.ref); err != nil || len(got.Releases) != 0 {
		t.Fatalf("AC-101 an environment with nothing live gave %+v, %v", got, err)
	}
}
