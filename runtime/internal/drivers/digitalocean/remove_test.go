package digitalocean_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/digitalocean"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// @obligation SV-94
// @obligation AC-55
func TestRemoveDeletesTheAppAndNeverTheDatabaseOrRegistryAndAskingTwiceIsSafe(t *testing.T) {
	h, s, environment := attached(t)
	drivertest.Deploy(t, s, environment, 1)
	removed, err := h.driver.Remove(t.Context(), environment)
	if err != nil || len(removed.Stopped) != 1 || len(removed.KeptData) != 1 || removed.Stopped[0].Kind != "app" {
		t.Fatalf("got %+v, %v, want the app stopped and the database kept", removed, err)
	}
	if deleted := h.deleted(); len(deleted) != 0 {
		t.Fatalf("deleted %v, want no database and no registry", deleted)
	}
	again, err := h.driver.Remove(t.Context(), environment)
	if err != nil || len(again.Stopped) != 0 || len(again.KeptData) != 1 {
		t.Fatalf("a second remove gave %+v, %v", again, err)
	}
}

func TestRemoveRefusesWhileARunStillPinsAReleaseAndTouchesNothing(t *testing.T) {
	h, s, environment := attached(t)
	first := drivertest.Deploy(t, s, environment, 1)
	h.pin(first.Digest, true)
	before := h.changes()
	if _, err := h.driver.Remove(t.Context(), environment); !errors.Is(err, drivers.ErrPinned) || h.changes() != before {
		t.Fatalf("got %v with %d changes, want ErrPinned and none", err, h.changes()-before)
	}
}

func TestRemoveSaysWhenTheAppCannotBeStopped(t *testing.T) {
	h, _, environment := attached(t)
	h.fake.forbidden["/v2/apps/"+h.fake.apps[0].id] = true
	_, err := h.driver.Remove(t.Context(), environment)
	if err == nil || !strings.Contains(err.Error(), "stopping the app") {
		t.Fatalf("got %v, want the stop refusal", err)
	}
}

// @obligation SV-94
// @obligation AC-55
func TestSleepAndWakeSayTheyAreNotSupportedBecauseOneInstanceAlwaysRuns(t *testing.T) {
	h, _, environment := attached(t)
	for name, err := range map[string]error{
		"sleep": h.driver.Sleep(t.Context(), environment), "wake": h.driver.Wake(t.Context(), environment),
	} {
		if !errors.Is(err, drivers.ErrNotSupported) || !errors.Is(err, digitalocean.ErrAlwaysOn) {
			t.Fatalf("%s gave %v, want not supported", name, err)
		}
	}
	for name, err := range map[string]error{
		"pause": h.driver.Pause(t.Context(), environment, drivers.Target{Agent: "a"}),
		"stop":  h.driver.Stop(t.Context(), environment, drivers.Target{Run: "r"}),
	} {
		if !errors.Is(err, drivers.ErrNotSupported) {
			t.Fatalf("%s gave %v, want not supported", name, err)
		}
	}
}

// @obligation SV-94
// @obligation AC-55
func TestEstimateIsLabelledAndShowsTheAlwaysOnFixedMonthlyCost(t *testing.T) {
	h, _, environment := attached(t)
	estimate, err := h.driver.EstimateCost(t.Context(), environment, drivers.Scaling{})
	if err != nil || estimate.Label != drivers.EstimateLabel || estimate.Currency != "USD" {
		t.Fatalf("got %+v, %v", estimate, err)
	}
	basis := strings.Join(estimate.Basis, " ")
	if estimate.Monthly < 25.14 || estimate.Monthly > 25.16 || !strings.Contains(basis, digitalocean.PriceDate) {
		t.Fatalf("the monthly cost is %v, basis %q, want 25.15 dated %s", estimate.Monthly, basis, digitalocean.PriceDate)
	}
	big, _ := h.driver.EstimateCost(t.Context(), environment, drivers.Scaling{MemoryMB: 4096})
	huge, _ := h.driver.EstimateCost(t.Context(), environment, drivers.Scaling{MemoryMB: 1 << 20})
	if big.Monthly != 70.15 || huge.Monthly <= big.Monthly {
		t.Fatalf("the 4096 MB estimate is %v and the huge one %v", big.Monthly, huge.Monthly)
	}
}

type armed struct{ once, repeat, cancel []wakes.Wake }

func (a *armed) Once(_ context.Context, w wakes.Wake) error { a.once = append(a.once, w); return nil }

func (a *armed) Repeat(_ context.Context, w wakes.Wake, _ entries.Schedule) error {
	a.repeat = append(a.repeat, w)
	return nil
}

func (a *armed) Cancel(_ context.Context, w wakes.Wake) error {
	a.cancel = append(a.cancel, w)
	return nil
}

func TestScheduleHandsWakesToTheAlwaysOnLoopAndMakesNoCloudSchedule(t *testing.T) {
	h, _, environment := attached(t)
	scheduler := &armed{}
	h.config.Scheduler = scheduler
	h.build(t)
	before := len(h.fake.sent)
	if err := h.driver.Schedule(t.Context(), environment, drivers.Wake{ID: "wake-1", Kind: drivers.WakeOnce}); err != nil {
		t.Fatal(err)
	}
	every := drivers.Wake{ID: "route-x", Kind: drivers.WakeEvery, Every: 5 * time.Minute}
	if err := h.driver.Schedule(t.Context(), environment, every); err != nil {
		t.Fatal(err)
	}
	if err := h.driver.Unschedule(t.Context(), environment, "wake-1"); err != nil {
		t.Fatal(err)
	}
	if len(scheduler.once) != 1 || len(scheduler.repeat) != 1 || len(scheduler.cancel) != 1 || len(h.fake.sent) != before {
		t.Fatalf("armed %+v with %d calls to DigitalOcean, want one of each and none", scheduler, len(h.fake.sent)-before)
	}
	if scheduler.repeat[0].Kind != wakes.KindRoute || scheduler.once[0].Kind != wakes.KindSweep {
		t.Fatalf("kinds %v and %v", scheduler.repeat[0].Kind, scheduler.once[0].Kind)
	}
}

func TestScheduleRefusesAKindAndACadenceItCannotArm(t *testing.T) {
	h, _, environment := attached(t)
	for _, wake := range []drivers.Wake{
		{ID: "x", Kind: "later"}, {ID: "x", Kind: drivers.WakeEvery, Every: 90e9}, {ID: "x", Kind: drivers.WakeEvery},
	} {
		if err := h.driver.Schedule(t.Context(), environment, wake); !errors.Is(err, digitalocean.ErrWake) {
			t.Fatalf("got %v for %+v, want ErrWake", err, wake)
		}
	}
}
