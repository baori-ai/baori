package gcp

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/jobrun"
	"github.com/baori-ai/baori/runtime/internal/drivers/rest"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// The two Cloud Run jobs of an environment and the longest one execution of each runs. The due job only ticks the held
// wakes; the run job carries one run past the request ceiling, so its timeout is the invocation end split rule 3 reads.
const (
	dueTimeout = 5 * time.Minute
	runTimeout = time.Hour
	keyCommand = "command"
	keyArgs    = "args"
)

// Jobs is the jobrun.Jobs of one environment: Ensure creates or updates a Cloud Run job keyed by its name, and Invoke
// starts one execution of the run job carrying the wake. The agent image's entrypoint ignores arguments, so every
// job's container command is the bootstrap, and its arguments are the guard's, the job's timeout as --time-left.
type Jobs struct {
	driver  *Driver
	n       names
	labels  map[string]string
	env     []any
	account string
}

var _ jobrun.Jobs = Jobs{}

// Jobs gives the jobs of an attached environment, reading the settings its service started with, so a job made later
// runs with the same database, trust policy and account.
func (d *Driver) Jobs(ctx context.Context, environment drivers.EnvironmentRef) (Jobs, error) {
	n, err := namesOf(environment)
	if err != nil {
		return Jobs{}, err
	}
	service, err := d.readService(ctx, n)
	if err != nil {
		return Jobs{}, err
	}
	env, _ := container(service)[keyEnv].([]any)
	return Jobs{
		driver: d, n: n, labels: labelsIn(service), env: env, account: text(child(service, keyTemplate), "serviceAccount"),
	}, nil
}

func seconds(span time.Duration) string { return strconv.Itoa(int(span.Seconds())) + "s" }

func (j Jobs) body(job jobrun.Job) doc {
	return doc{keyLabels: j.labels, keyTemplate: doc{keyTemplate: doc{
		"timeout": seconds(job.Timeout), "maxRetries": 0, "serviceAccount": j.account,
		"volumes": []any{doc{keyName: socketName, "cloudSqlInstance": doc{"instances": []string{j.n.connection()}}}},
		"containers": []any{doc{
			"image": job.Image, keyCommand: jobrun.Command(), keyArgs: jobrun.ArgsOf(job), keyEnv: j.env,
			"volumeMounts": []any{doc{keyName: socketName, "mountPath": socketDir}},
		}},
	}}}
}

func (j Jobs) address(name string) string { return "/v2/" + j.n.parent() + "/jobs/" + name }

func (j Jobs) change(ctx context.Context, job jobrun.Job) (rest.Request, error) {
	var current doc
	_, err := j.driver.client(hostRun).Call(ctx, rest.Request{Method: http.MethodGet, Path: j.address(job.Name)}, &current)
	if rest.IsStatus(err, http.StatusNotFound) {
		return rest.Request{
			Method: http.MethodPost, Path: "/v2/" + j.n.parent() + "/jobs", JSON: j.body(job),
			Query: map[string][]string{"jobId": {job.Name}},
		}, nil
	}
	body := j.body(job)
	body["etag"] = text(current, "etag")
	return rest.Request{Method: http.MethodPatch, Path: j.address(job.Name), JSON: body}, err
}

// Ensure creates the job, or sets the image, the command line and the timeout of the one with its name, with the
// etag it read, so a deploy changes the job in place and never over a change it did not see.
func (j Jobs) Ensure(ctx context.Context, job jobrun.Job) error {
	request, err := j.change(ctx, job)
	if err != nil {
		return err
	}
	var started operation
	if _, err := j.driver.client(hostRun).Call(ctx, request, &started); err != nil {
		return err
	}
	return j.driver.waitRun(ctx, started)
}

// Invoke starts one execution of the run job at once for the wake, and does not wait for it to finish.
func (j Jobs) Invoke(ctx context.Context, wake wakes.Wake) error {
	payload, err := json.Marshal(wakes.Payload{
		Kind: wake.Kind, Name: wake.Name, At: wake.At.UTC().Format(time.RFC3339), Step: wake.Step,
	})
	if err != nil {
		return err
	}
	args := jobrun.InvokeArgs(payload, runTimeout)
	body := doc{"overrides": doc{"containerOverrides": []any{doc{keyArgs: args}}}}
	request := rest.Request{
		Method: http.MethodPost, Path: j.address(j.n.env+"-"+jobrun.KindRun) + ":run", JSON: body,
	}
	_, err = j.driver.client(hostRun).Do(ctx, request)
	return err
}

func environmentJobs(n names, image string) []jobrun.Job {
	return []jobrun.Job{
		jobrun.DueJob(n.env+"-"+jobrun.KindDue, image, dueTimeout),
		{Kind: jobrun.KindRun, Name: n.env + "-" + jobrun.KindRun, Image: image, Args: []string{"wake"}, Timeout: runTimeout},
	}
}

func (d *Driver) ensureJobs(ctx context.Context, environment drivers.EnvironmentRef, image string) error {
	jobs, err := d.Jobs(ctx, environment)
	if err != nil {
		return err
	}
	for _, job := range environmentJobs(jobs.n, image) {
		if err := jobs.Ensure(ctx, job); err != nil {
			return err
		}
	}
	return nil
}
