package azure

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/jobrun"
	"github.com/baori-ai/baori/runtime/internal/drivers/rest"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/held"
)

const (
	runTimeout     = 30 * time.Minute
	dueCadence     = "*/1 * * * *"
	minutesInHour  = 60
	hoursInDay     = 24
	zoneUTC        = "UTC"
	jobCPU         = 0.25
	jobMemory      = "0.5Gi"
	wakeCommand    = "wake"
	versionJob     = "2026-07-01"
	keyCommand     = "command"
	keyArgs        = "args"
	jobParallelism = 1
)

// ErrWake refuses a wake the driver cannot arm.
var ErrWake = fmt.Errorf("%w: the wake is refused", drivers.ErrNotSupported)

// ErrNoHeld says the held-wakes scheduler is not wired, so no wake can be armed.
var ErrNoHeld = fmt.Errorf("%w: no held-wakes scheduler is wired to this driver, so wakes are not armed",
	drivers.ErrNotSupported)

func (d *Driver) jobBody(n names, s shape, job jobrun.Job) map[string]any {
	configuration := map[string]any{
		"triggerType": "Manual", "replicaTimeout": int(job.Timeout.Seconds()), "replicaRetryLimit": 0,
		"manualTriggerConfig": map[string]any{keyParallelism: jobParallelism, keyCompletion: 1},
		"registries":          d.registries(n.place), "secrets": s.secrets,
	}
	if job.Cadence != "" {
		configuration["triggerType"] = "Schedule"
		delete(configuration, "manualTriggerConfig")
		configuration["scheduleTriggerConfig"] = map[string]any{
			keyCron: job.Cadence, keyParallelism: jobParallelism, keyCompletion: 1,
		}
	}
	return map[string]any{
		keyLocation: n.region, keyTags: s.tags,
		keyIdentity: s.assigned(),
		keyProperties: map[string]any{
			"environmentId": s.managed, keyConfiguration: configuration,
			keyTemplate: map[string]any{keyContainers: []map[string]any{{
				keyName: containerName, "image": job.Image, keyCommand: jobrun.Command(), keyArgs: jobrun.ArgsOf(job),
				keyEnv:      s.env,
				"resources": map[string]any{keyCPU: jobCPU, keyMemory: jobMemory},
			}}},
		},
	}
}

func (d *Driver) createJobs(ctx context.Context, n names, s shape) error {
	for _, job := range []jobrun.Job{
		{
			Kind: jobrun.KindDue, Name: n.dueJob(), Image: d.cfg.BaseImage, Args: held.DueArgs(),
			Timeout: runTimeout, Cadence: dueCadence,
		},
		{
			Kind: jobrun.KindRun, Name: n.runJob(), Image: d.cfg.BaseImage, Args: []string{wakeCommand},
			Timeout: runTimeout,
		},
	} {
		if err := d.put(ctx, n.jobPath(job.Name), versionJob, d.jobBody(n, s, job)); err != nil {
			return err
		}
	}
	return nil
}

type jobState struct {
	Properties struct {
		Template      map[string]any `json:"template"`
		Configuration map[string]any `json:"configuration"`
	} `json:"properties"`
}

func (d *Driver) readJob(ctx context.Context, n names, name string) (jobState, error) {
	var state jobState
	read := rest.Request{Method: http.MethodGet, Path: n.jobPath(name), Query: query(versionJob)}
	_, err := d.arm().Call(ctx, read, &state)
	return state, err
}

func (d *Driver) patchJob(ctx context.Context, n names, name string, change func(jobState)) error {
	state, err := d.readJob(ctx, n, name)
	if err != nil {
		return err
	}
	change(state)
	_, err = d.send(ctx, rest.Request{
		Method: http.MethodPatch, Path: n.jobPath(name), Query: query(versionJob),
		JSON: map[string]any{keyProperties: map[string]any{
			keyTemplate: state.Properties.Template, keyConfiguration: state.Properties.Configuration,
		}},
	})
	return err
}

func (d *Driver) pointJobs(ctx context.Context, n names, reference string) error {
	for _, name := range []string{n.dueJob(), n.runJob()} {
		err := d.patchJob(ctx, n, name, func(state jobState) { containerOf(state.Properties.Template)["image"] = reference })
		if err != nil {
			return err
		}
	}
	return nil
}

// Jobs is the jobrun.Jobs of one environment: its two Container Apps jobs.
type Jobs struct {
	driver *Driver
	n      names
}

var _ jobrun.Jobs = (*Jobs)(nil)

// Jobs gives the environment's job seam.
func (d *Driver) Jobs(environment drivers.EnvironmentRef) (*Jobs, error) {
	n, err := namesOf(environment)
	return &Jobs{driver: d, n: n}, err
}

func (j *Jobs) name(job jobrun.Job) string {
	switch {
	case strings.HasPrefix(job.Name, j.n.env+"-"):
		return job.Name
	case job.Kind == jobrun.KindDue:
		return j.n.dueJob()
	}
	return j.n.runJob()
}

// Ensure updates the environment's due or run job in place to the image, command line, timeout and, for the due job,
// cron cadence described, keyed by its name. Both jobs are made by AttachEnvironment, whose secrets only an attach
// holds, so Ensure never creates one.
func (j *Jobs) Ensure(ctx context.Context, job jobrun.Job) error {
	return j.driver.patchJob(ctx, j.n, j.name(job), func(state jobState) {
		container := containerOf(state.Properties.Template)
		container["image"], container[keyCommand], container[keyArgs] = job.Image, jobrun.Command(), jobrun.ArgsOf(job)
		state.Properties.Configuration["replicaTimeout"] = int(job.Timeout.Seconds())
		if job.Cadence != "" {
			state.Properties.Configuration["scheduleTriggerConfig"] = map[string]any{
				keyCron: job.Cadence, keyParallelism: jobParallelism, keyCompletion: 1,
			}
		}
	})
}

// Invoke starts one execution of the run job carrying the wake, with no wait for it to end.
func (j *Jobs) Invoke(ctx context.Context, wake wakes.Wake) error {
	state, err := j.driver.readJob(ctx, j.n, j.n.runJob())
	if err != nil {
		return err
	}
	payload, err := json.Marshal(wakes.Payload{
		Kind: wake.Kind, Name: wake.Name, At: wake.At.UTC().Format(time.RFC3339), Step: wake.Step,
	})
	if err != nil {
		return err
	}
	container := containerOf(state.Properties.Template)
	container[keyCommand], container[keyArgs] = jobrun.Command(), jobrun.InvokeArgs(payload, runTimeout)
	_, err = j.driver.arm().Do(ctx, rest.Request{
		Method: http.MethodPost, Path: j.n.jobPath(j.n.runJob()) + "/start", Query: query(versionJob),
		JSON: map[string]any{keyTemplate: map[string]any{keyContainers: []any{container}}},
	})
	return err
}

func cadenceOf(wake drivers.Wake) (entries.Schedule, error) {
	minutes := int(wake.Every / time.Minute)
	switch {
	case wake.Every <= 0 || wake.Every%time.Minute != 0:
		return entries.Schedule{}, fmt.Errorf("%w: a repeating wake repeats every whole number of minutes", ErrWake)
	case minutes < minutesInHour && minutesInHour%minutes == 0:
		return entries.Schedule{Cadence: "everyMinutes", Every: minutes, Zone: zoneUTC}, nil
	case minutes == minutesInHour:
		return entries.Schedule{Cadence: "hourly", Zone: zoneUTC}, nil
	case minutes == minutesInHour*hoursInDay:
		hour, minute := wake.At.UTC().Hour(), wake.At.UTC().Minute()
		return entries.Schedule{Cadence: "daily", Hour: &hour, Minute: &minute, Zone: zoneUTC}, nil
	}
	return entries.Schedule{}, fmt.Errorf("%w: a repeating wake repeats every minute count dividing an hour, hourly "+
		"or daily, not every %v", ErrWake, wake.Every)
}

// Schedule hands the wake to the held-wakes scheduler, which keeps it in the run database; the one repeating due job
// every minute fires it. The driver creates no job of its own for a wake, so there is nothing to clean up after one.
func (d *Driver) Schedule(ctx context.Context, _ drivers.EnvironmentRef, wake drivers.Wake) error {
	if d.cfg.Held == nil {
		return ErrNoHeld
	}
	armed := wakes.Wake{Kind: wakes.KindSweep, Name: wake.ID, At: wake.At}
	if strings.HasPrefix(wake.ID, wakes.RoutePrefix) {
		armed.Kind = wakes.KindRoute
	}
	switch wake.Kind {
	case drivers.WakeOnce:
		return d.cfg.Held.Once(ctx, armed)
	case drivers.WakeEvery:
		cadence, err := cadenceOf(wake)
		if err != nil {
			return err
		}
		return d.cfg.Held.Repeat(ctx, armed, cadence)
	}
	return fmt.Errorf("%w: its kind is once or every, found %q", ErrWake, wake.Kind)
}

// Unschedule cancels the wake in the held-wakes scheduler; one already gone counts as cancelled.
func (d *Driver) Unschedule(ctx context.Context, _ drivers.EnvironmentRef, wakeID string) error {
	if d.cfg.Held == nil {
		return ErrNoHeld
	}
	return d.cfg.Held.Cancel(ctx, wakes.Wake{Name: wakeID})
}
