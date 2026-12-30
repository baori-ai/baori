package driver_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
)

// limitRig is an environment whose own guard says how many older releases hold waiting runs.
type limitRig struct {
	*stopRig
	d *driver.Driver
}

// older adds waiting runs on so many releases, from one number to another.
func (r limitRig) older(t *testing.T, from, to int) {
	t.Helper()
	for n := from; n <= to; n++ {
		waitingOn(t, r.stopRig, fmt.Sprintf("run_%d", n), drivertest.Digest(100+n))
	}
}

func (r limitRig) keep(t *testing.T, n int) (drivers.PinsChosen, error) {
	t.Helper()
	return r.d.ChoosePins(t.Context(), r.ref, drivers.PinChoice{Release: drivertest.Digest(100 + n)}, person())
}

// deploys tries the next release and gives its refusal, after proving that a refused one published nothing.
func (r limitRig) deploys(t *testing.T, n int) *drivers.PinLimitError {
	t.Helper()
	before := len(r.fake.functions[r.ref.ID].versions)
	image := r.harness.trusted.Image(t, "registry.example/acme/agent", drivertest.Digest(n))
	_, err := r.d.Deploy(t.Context(), r.ref, image)
	var limit *drivers.PinLimitError
	if errors.As(err, &limit) {
		if len(r.fake.functions[r.ref.ID].versions) != before {
			t.Error("AC-103 a refused deploy published a version")
		}
		return limit
	}
	if err != nil {
		t.Fatal(err)
	}
	return nil
}

// unblocked proves that a rollback and an emergency stop pass whatever waits.
func (r limitRig) unblocked(t *testing.T) {
	t.Helper()
	if _, err := r.d.RollbackTo(t.Context(), r.ref, drivertest.Digest(1)); err != nil {
		t.Errorf("AC-103 the rollback gave %v", err)
	}
	if _, err := r.d.RaiseStop(t.Context(), r.ref, person()); err != nil {
		t.Errorf("AC-103 the stop gave %v", err)
	}
	r.release(t)
}

// @obligation AC-103
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC103ASixthOlderReleaseNeedsASignedKeepAndAnEleventhIsRefusedEvenSo(t *testing.T) {
	stop := newStopRig(t, -1)
	r := limitRig{stopRig: stop, d: asked(t, stop, stop.harness)}
	r.older(t, 1, 5)
	if limit := r.deploys(t, 2); limit != nil {
		t.Fatalf("AC-103 with 5 older releases the deploy gave %v", limit)
	}
	r.unblocked(t)
	r.older(t, 6, 6)
	limit := r.deploys(t, 3)
	if limit == nil || limit.Releases != 6 || limit.Allowed != 5 || limit.Runs != 6 || limit.Oldest == "" {
		t.Fatalf("AC-103 with 6 older releases the deploy gave %+v", limit)
	}
	r.unblocked(t)
	if got, err := r.keep(t, 6); err != nil || got.Already {
		t.Fatalf("AC-103 the keep gave %+v, %v", got, err)
	}
	if limit := r.deploys(t, 3); limit != nil {
		t.Fatalf("AC-103 after a signed keep the deploy gave %v", limit)
	}
	r.older(t, 7, 11)
	for n := 7; n <= 10; n++ {
		if _, err := r.keep(t, n); err != nil {
			t.Fatalf("AC-103 keep %d gave %v", n, err)
		}
	}
	if _, err := r.keep(t, 11); !errors.As(err, &limit) || limit.Releases != 11 {
		t.Fatalf("AC-103 a sixth keep gave %v", err)
	}
	if limit := r.deploys(t, 4); limit == nil || limit.Releases != 11 || limit.Allowed != 10 {
		t.Fatalf("AC-103 with 11 older releases the deploy gave %+v", limit)
	}
	r.unblocked(t)
}

// @obligation AC-103
func TestAC103AKeepOfAReleaseNothingWaitsOnChangesNothing(t *testing.T) {
	stop := newStopRig(t, -1)
	r := limitRig{stopRig: stop, d: asked(t, stop, stop.harness)}
	if got, err := r.keep(t, 1); err != nil || !got.Already {
		t.Fatalf("AC-103 a keep of nothing gave %+v, %v", got, err)
	}
	if _, err := r.d.ChoosePins(t.Context(), drivers.EnvironmentRef{}, drivers.PinChoice{}, person()); err == nil {
		t.Error("AC-103 an environment with no name was chosen for")
	}
	egret := drivers.Asked{Kind: "egret", Key: "K-2", At: noon()}
	choice := drivers.PinChoice{Release: drivertest.Digest(1), Cancel: true}
	if _, err := r.d.ChoosePins(t.Context(), r.ref, choice, egret); err == nil {
		t.Error("AC-103 the guard took a choice of Egret's")
	}
}
