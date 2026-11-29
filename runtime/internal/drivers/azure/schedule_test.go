package azure_test

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/azure"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/drivers/jobrun"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// stopSignals is how many stop signals a test sends before the drive reads one, as a cloud may send SIGTERM twice,
// so every send finds room and no sender is left blocked when the test ends.
const stopSignals = 3

func (h *harness) job(ref drivers.EnvironmentRef, suffix string) string {
	return toJSON(h.fake.stored[strings.ToLower(pathOf(ref, "Microsoft.App/jobs/"+ref.ID+suffix))])
}

// @obligation AC-41
// @obligation SV-71
func TestAC41AttachCreatesOnlyTheOneRepeatingDueJobEveryMinuteAndTheRunJob(t *testing.T) {
	h, ref := attach(t)
	due, run := h.job(ref, "-due"), h.job(ref, "-run")
	for _, want := range []string{
		`"triggerType":"Schedule"`, `"cronExpression":"*/1 * * * *"`, `"args":["wake","--due","--time-left","30m0s"]`,
		`"command":["/var/task/bootstrap"]`,
	} {
		if !strings.Contains(due, want) {
			t.Errorf("the due job lacks %s: %s", want, due)
		}
	}
	if !strings.Contains(run, `"triggerType":"Manual"`) || !strings.Contains(run, `"replicaTimeout":1800`) ||
		!strings.Contains(run, `"command":["/var/task/bootstrap"],`) {
		t.Errorf("the run job is not a manual job with a 30 minute timeout: %s", run)
	}
	jobs := 0
	for path := range h.fake.stored {
		if strings.Contains(path, "/jobs/") {
			jobs++
		}
	}
	if jobs != 2 {
		t.Fatalf("attach made %d jobs, want the due job and the run job", jobs)
	}
}

const approval = "approval-1"

func (h *harness) arm(t *testing.T, ref drivers.EnvironmentRef, wakes ...drivers.Wake) {
	t.Helper()
	for _, wake := range wakes {
		if err := h.driver.Schedule(t.Context(), ref, wake); err != nil {
			t.Fatalf("%s: %v", wake.ID, err)
		}
	}
}

// @obligation AC-41
// @obligation SV-71
func TestAC41ScheduleGivesOnceAndRepeatingWakesToTheHeldWakesSchedulerAndCreatesNoJob(t *testing.T) {
	h, ref := attach(t)
	writes := h.fake.changes()
	at := time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC)
	h.arm(t, ref,
		drivers.Wake{ID: approval, Kind: drivers.WakeOnce, At: at},
		drivers.Wake{ID: wakes.RoutePrefix + "nightly", Kind: drivers.WakeEvery, Every: 15 * time.Minute, At: at},
		drivers.Wake{ID: "hourly", Kind: drivers.WakeEvery, Every: time.Hour, At: at},
		drivers.Wake{ID: "daily", Kind: drivers.WakeEvery, Every: 24 * time.Hour, At: at})
	held := h.held
	if len(held.once) != 1 || held.once[0].Name != approval || len(held.repeated) != 3 ||
		held.repeated[0].Kind != wakes.KindRoute || held.cadences[0].Every != 15 || held.cadences[1].Cadence != "hourly" ||
		*held.cadences[2].Hour != 9 || h.fake.changes() != writes {
		t.Fatalf("the held scheduler saw %+v and the cloud %d new writes", held, h.fake.changes()-writes)
	}
}

// @obligation AC-41
// @obligation SV-71
func TestAC41UnscheduleCancelsTheWakeInTheHeldWakesScheduler(t *testing.T) {
	h, ref := attach(t)
	err := h.driver.Unschedule(t.Context(), ref, approval)
	if err != nil || !slices.Equal(h.held.cancelled, []string{approval}) {
		t.Fatalf("got %v and %v cancelled", err, h.held.cancelled)
	}
}

// @obligation AC-41
// @obligation SV-71
func TestAC41ABadRepeatOrKindIsRefusedAndNoHeldSchedulerSaysNotSupported(t *testing.T) {
	h, ref := attach(t)
	for _, wake := range []drivers.Wake{
		{ID: "a", Kind: drivers.WakeEvery, Every: 90 * time.Second},
		{ID: "b", Kind: drivers.WakeEvery, Every: 7 * time.Minute},
		{ID: "c", Kind: "sometimes"},
	} {
		if err := h.driver.Schedule(t.Context(), ref, wake); !errors.Is(err, azure.ErrWake) {
			t.Errorf("%s: got %v, want ErrWake", wake.ID, err)
		}
	}
	bare, err := azure.New(azure.Config{Env: envOf(h.fake)})
	if err != nil {
		t.Fatal(err)
	}
	err = bare.Schedule(t.Context(), ref, drivers.Wake{ID: "x", Kind: drivers.WakeOnce})
	if !errors.Is(err, azure.ErrNoHeld) ||
		!errors.Is(bare.Unschedule(t.Context(), ref, "x"), drivers.ErrNotSupported) {
		t.Fatal("a driver with no held-wakes scheduler armed a wake")
	}
}

// @obligation AC-41
// @obligation SV-71
func TestAC41ADeployPointsBothJobsAtTheNewImage(t *testing.T) {
	h, ref := attach(t)
	h.deploy(t, ref, 1)
	for _, suffix := range []string{"-due", "-run"} {
		if !strings.Contains(h.job(ref, suffix), "acme.azurecr.io/agent@"+drivertest.Digest(1)) {
			t.Errorf("the %s job did not move to the new image: %s", suffix, h.job(ref, suffix))
		}
	}
}

// @obligation AC-41
// @obligation SV-71
func TestAC41EnsureUpdatesTheDueAndRunJobsInPlaceKeepingTheirSecrets(t *testing.T) {
	h, ref := attach(t)
	jobs, err := h.driver.Jobs(ref)
	if err != nil {
		t.Fatal(err)
	}
	image := "acme.azurecr.io/agent@" + drivertest.Digest(2)
	for _, job := range []jobrun.Job{
		{
			Kind: jobrun.KindDue, Image: image, Args: []string{"wake", "--due"}, Timeout: 5 * time.Minute,
			Cadence: "*/2 * * * *",
		},
		{Kind: jobrun.KindRun, Name: ref.ID + "-run", Image: image, Args: []string{"wake"}, Timeout: time.Hour},
	} {
		if err := jobs.Ensure(t.Context(), job); err != nil {
			t.Fatal(err)
		}
	}
	due := h.job(ref, "-due")
	if !strings.Contains(due, `"*/2 * * * *"`) || !strings.Contains(due, `"replicaTimeout":300`) ||
		!strings.Contains(h.job(ref, "-run"), `"replicaTimeout":3600`) || !strings.Contains(due, "database-url") {
		t.Fatalf("Ensure did not update the jobs in place: %s", due)
	}
	if _, err := h.driver.Jobs(drivers.EnvironmentRef{ID: "x"}); err == nil {
		t.Error("a reference that is not ours was accepted")
	}
}

// @obligation AC-44
// @obligation SV-73
func TestAC44InvokeStartsOneRunJobExecutionCarryingTheWake(t *testing.T) {
	h, ref := attach(t)
	jobs, _ := h.driver.Jobs(ref)
	if err := jobs.Invoke(t.Context(), wakes.Wake{Kind: wakes.KindSweep, Name: "continue-run_1"}); err != nil {
		t.Fatal(err)
	}
	var started string
	for _, one := range h.fake.calls {
		if strings.HasSuffix(one.path, ref.ID+"-run/start") {
			started += one.body
		}
	}
	carried := strings.Contains(started, `"args":["wake","--wake","{\"kind\":\"sweep\",\"name\":\"continue-run_1\"`)
	timed := strings.Contains(started, `,"--time-left","30m0s"],"command":["/var/task/bootstrap"]`)
	if !carried || !timed || !strings.Contains(started, "database-url") ||
		strings.Count(started, `"containers"`) != 1 {
		t.Fatalf("the run job start was %s", started)
	}
}

// @obligation AC-44
// @obligation SV-73
func TestAC44ASigtermMidStepArmsExactlyOneContinueWakeAndNoStepResultIsLost(t *testing.T) {
	stop := make(chan os.Signal, stopSignals)
	armed := []string{}
	saved := []string{}
	running := make(chan struct{})
	stopper := azure.Stopper{
		Execution: jobrun.Execution{Started: baseTime(), Timeout: 30 * time.Minute, Stop: stop}, Run: runID,
		OnStop: func(_ context.Context, run string) error { armed = append(armed, run); return nil },
	}
	go func() { <-running; stop <- os.Interrupt; stop <- os.Interrupt }()
	err := stopper.Step(t.Context(), func(ctx context.Context) error {
		close(running)
		<-ctx.Done()
		saved = append(saved, "step-result")
		return ctx.Err()
	})
	if err != nil || len(armed) != 1 || armed[0] != runID || len(saved) != 1 {
		t.Fatalf("got %v, armed %v, saved %v, want one wake and the step result kept", err, armed, saved)
	}
	if end := stopper.Execution.End(); !end.Equal(baseTime().Add(30 * time.Minute)) {
		t.Fatalf("the invocation end is %v", end)
	}
}

// @obligation AC-44
// @obligation SV-73
func TestAC44AStepThatEndsFirstArmsNothingAndAStepErrorIsReturned(t *testing.T) {
	armed := 0
	stopper := azure.Stopper{
		Execution: jobrun.Execution{Stop: make(chan os.Signal)}, Run: runID,
		OnStop: func(context.Context, string) error { armed++; return nil },
	}
	boom := errors.New("step failed")
	if err := stopper.Step(t.Context(), func(context.Context) error { return boom }); !errors.Is(err, boom) || armed != 0 {
		t.Fatalf("got %v and %d wakes armed", err, armed)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := stopper.Step(ctx, func(ctx context.Context) error { <-ctx.Done(); return nil }); err != nil || armed != 0 {
		t.Fatalf("a cancelled parent gave %v and %d wakes armed", err, armed)
	}
}

// @obligation AC-44
// @obligation SV-73
func TestAC44AStopThatCannotArmTheWakeReportsItAfterTheStepSavedItsResult(t *testing.T) {
	stop := make(chan os.Signal, 1)
	stop <- os.Interrupt
	failed := errors.New("arming failed")
	stopper := azure.Stopper{
		Execution: jobrun.Execution{Stop: stop}, Run: runID,
		OnStop: func(context.Context, string) error { return failed },
	}
	err := stopper.Step(t.Context(), func(ctx context.Context) error { <-ctx.Done(); return nil })
	if !errors.Is(err, failed) {
		t.Fatalf("got %v, want the arming error", err)
	}
}
