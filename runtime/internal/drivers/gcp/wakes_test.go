package gcp_test

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/drivers/gcp"
	"github.com/baori-ai/baori/runtime/internal/drivers/jobrun"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

func (f *fakeGoogle) jobOf(ref drivers.EnvironmentRef, kind string) doc {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.jobs["projects/"+project+"/locations/"+region+"/jobs/"+ref.ID+"-"+kind]
}

func jobContainer(job doc) doc {
	return job["template"].(doc)["template"].(doc)["containers"].([]any)[0].(doc)
}

// @obligation AC-49
func TestAC49TheTickIsOneCloudSchedulerJobEachMinuteThatRunsTheDueJobWithAnOAuthTokenForGoogleAPIs(t *testing.T) {
	h, ref := ready(t)
	tick := h.fake.tickOf(ref)
	target := tick["httpTarget"].(doc)
	wantURI := "https://run.googleapis.com/v2/projects/" + project + "/locations/" + region + "/jobs/" + ref.ID +
		"-due:run"
	body, _ := base64.StdEncoding.DecodeString(target["body"].(string))
	if tick["schedule"] != "* * * * *" || tick["timeZone"] != "UTC" || target["uri"] != wantURI ||
		target["httpMethod"] != "POST" || string(body) != "{}" {
		t.Errorf("the tick is %v, want a minute cadence posting to the due job", tick)
	}
	token := target["oauthToken"].(doc)
	if token["serviceAccountEmail"] != account || token["scope"] != "https://www.googleapis.com/auth/cloud-platform" ||
		target["oidcToken"] != nil {
		t.Errorf("the tick signs with %v, want an OAuth token because the target is a Google API", target)
	}
}

func TestAC49TheDueAndRunJobsRunTheGuardWithTheTimeoutsAndTheSocketAndFollowEachDeploy(t *testing.T) {
	h, ref := ready(t)
	due, run := h.fake.jobOf(ref, jobrun.KindDue), h.fake.jobOf(ref, jobrun.KindRun)
	if got := jobContainer(due)["args"]; strings.Join(toStrings(got), " ") != "wake --due --time-left 5m0s" ||
		strings.Join(toStrings(jobContainer(run)["command"]), " ") != "/var/task/bootstrap" ||
		due["template"].(doc)["template"].(doc)["timeout"] != "300s" ||
		run["template"].(doc)["template"].(doc)["timeout"] != "3600s" {
		t.Errorf("the jobs are %v and %v, want wake --due at 300s and a run job at 3600s", due, run)
	}
	h.deploy(t, ref, 1)
	want := repository + "@" + drivertest.Digest(1)
	if jobContainer(h.fake.jobOf(ref, jobrun.KindDue))["image"] != want ||
		jobContainer(h.fake.jobOf(ref, jobrun.KindRun))["image"] != want {
		t.Errorf("after a deploy the jobs run %v, want %s", jobContainer(h.fake.jobOf(ref, jobrun.KindRun))["image"], want)
	}
	if h.fake.jobOf(ref, jobrun.KindRun)[fieldLabels].(doc)["baori-managed"] != labelTrue {
		t.Errorf("the job lost its labels on update")
	}
}

func toStrings(raw any) []string {
	out := []string{}
	for _, one := range raw.([]any) {
		out = append(out, one.(string))
	}
	return out
}

func TestAC49InvokeStartsOneExecutionOfTheRunJobCarryingTheWake(t *testing.T) {
	h, ref := ready(t)
	jobs, err := h.driver.Jobs(t.Context(), ref)
	if err != nil {
		t.Fatalf("Jobs: %v", err)
	}
	wake := wakes.Wake{Kind: wakes.KindSweep, Name: "continue-run1", At: time.Date(2026, 11, 28, 12, 5, 0, 0, time.UTC)}
	if err := jobs.Invoke(t.Context(), wake); err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	runs := h.fake.runs
	args := toStrings(runs[0]["body"].(doc)["overrides"].(doc)["containerOverrides"].([]any)[0].(doc)["args"])
	var payload wakes.Payload
	_ = json.Unmarshal([]byte(args[2]), &payload)
	if len(runs) != 1 || !strings.HasSuffix(runs[0]["job"].(string), "-run") || args[0] != verbWake ||
		payload.Name != "continue-run1" || payload.At != "2026-11-28T12:05:00Z" ||
		strings.Join(args[3:], " ") != "--time-left 1h0m0s" {
		t.Errorf("the executions are %v, want one of the run job with the wake in its arguments", runs)
	}
}

func TestAC49EnsureChangesAJobInPlaceWithItsEtagAndCreatesOneThatIsMissing(t *testing.T) {
	h, ref := ready(t)
	jobs, _ := h.driver.Jobs(t.Context(), ref)
	job := jobrun.Job{
		Kind: jobrun.KindRun, Name: ref.ID + "-run", Image: "img@sha256:1", Args: []string{verbWake}, Timeout: time.Minute,
	}
	if err := jobs.Ensure(t.Context(), job); err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	made := jobrun.Job{
		Kind: "extra", Name: ref.ID + "-extra", Image: "img@sha256:2", Args: []string{verbWake}, Timeout: time.Hour,
	}
	if err := jobs.Ensure(t.Context(), made); err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	if h.fake.jobOf(ref, "run")["etag"] != "job-etag-2" || h.fake.jobOf(ref, "extra") == nil ||
		jobContainer(h.fake.jobOf(ref, "run"))["image"] != "img@sha256:1" {
		t.Errorf("the jobs are %v, want the run job patched in place and the extra one made", h.fake.jobs)
	}
	unknown := drivers.EnvironmentRef{Location: ref.Location, ID: "bad"}
	if _, err := h.driver.Jobs(t.Context(), unknown); !errors.Is(err, gcp.ErrLocation) {
		t.Errorf("got %v, want ErrLocation", err)
	}
}

// @obligation AC-49
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC49ScheduleAndUnscheduleGoToTheHeldWakesWithTheCadenceKinds(t *testing.T) {
	h, ref := ready(t)
	at := time.Date(2026, 11, 28, 6, 30, 0, 0, time.UTC)
	once := drivers.Wake{ID: "approval-1", Kind: drivers.WakeOnce, At: at}
	if err := h.driver.Schedule(t.Context(), ref, once); err != nil {
		t.Fatalf("Schedule: %v", err)
	}
	for _, every := range []time.Duration{5 * time.Minute, time.Hour, 24 * time.Hour} {
		wake := drivers.Wake{ID: wakes.RoutePrefix + "x", Kind: drivers.WakeEvery, Every: every, At: at}
		if err := h.driver.Schedule(t.Context(), ref, wake); err != nil {
			t.Errorf("Schedule every %v: %v", every, err)
		}
	}
	if err := h.driver.Unschedule(t.Context(), ref, "approval-1"); err != nil {
		t.Fatalf("Unschedule: %v", err)
	}
	if len(h.held.once) != 1 || h.held.once[0].Kind != wakes.KindSweep || len(h.held.repeating) != 3 ||
		h.held.repeating[0].Kind != wakes.KindRoute || h.held.cancelled[0] != "approval-1" {
		t.Errorf("the held wakes are %v %v %v, want one once, three repeating and the cancel", h.held.once,
			h.held.repeating, h.held.cancelled)
	}
	if got := h.fake.sent("POST", "/v1/projects/"+project+"/locations/"+region+"/jobs"); len(got) != 1 {
		t.Errorf("there were %d Cloud Scheduler calls, want only the attach's tick", len(got))
	}
}

func TestAC49AWakeTheDriverCannotHoldIsRefusedNamingWhy(t *testing.T) {
	h, ref := ready(t)
	for _, wake := range []drivers.Wake{
		{ID: "a", Kind: "sometimes"},
		{ID: "a", Kind: drivers.WakeEvery, Every: 90 * time.Second},
		{ID: "a", Kind: drivers.WakeEvery, Every: 7 * time.Minute},
		{ID: "a", Kind: drivers.WakeEvery},
		{ID: "a", Kind: drivers.WakeEvery, Every: 36 * time.Hour},
	} {
		if err := h.driver.Schedule(t.Context(), ref, wake); !errors.Is(err, gcp.ErrWake) ||
			!errors.Is(err, drivers.ErrNotSupported) {
			t.Errorf("%+v gave %v, want ErrWake", wake, err)
		}
	}
}

func TestAC49WithNoHeldWakesSchedulerTheWakeMethodsAndTheControlsSayTheyAreNotSupported(t *testing.T) {
	h := newHarnessWith(t, drivertest.NewSigner(t), func(cfg *gcp.Config) { cfg.Held = nil })
	ref := h.attach(t)
	for name, err := range map[string]error{
		"Schedule":   h.driver.Schedule(t.Context(), ref, drivers.Wake{ID: "a", Kind: drivers.WakeOnce}),
		"Unschedule": h.driver.Unschedule(t.Context(), ref, "a"),
		"Pause":      h.driver.Pause(t.Context(), ref, drivers.Target{Agent: "a"}),
		"Stop":       h.driver.Stop(t.Context(), ref, drivers.Target{Agent: "a"}),
	} {
		if !errors.Is(err, drivers.ErrNotSupported) {
			t.Errorf("%s gave %v, want ErrNotSupported", name, err)
		}
	}
}
