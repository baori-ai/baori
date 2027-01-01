// Package keyedwire is the part of the guard's keyed wakes that needs none of its serving state: the keyed handler map
// with its log line, the run a wake is of, the Lambda async self-invoke a branch runs through, and the job stop signal
// of a cloud install that holds its wakes in its own store.
package keyedwire

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/release"
	"github.com/baori-ai/baori/runtime/internal/engine/branchrun"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// The log line every keyed wake handler writes, and its outcomes.
const (
	keyedLogged  = "keyed wake handled"
	keyedDone    = "handled"
	keyedRefused = "refused"
	keyedFailed  = "failed"
)

// The settings and request the Lambda async self-invoke reads and sends.
const (
	FunctionNameKey = "AWS_LAMBDA_FUNCTION_NAME"
	// FunctionVersionKey is the published version of the function this invocation runs, which Lambda sets.
	FunctionVersionKey = release.VersionSetting
	lambdaService      = "lambda"
	InvocationHeader   = "X-Amz-Invocation-Type"
	invocationEvent    = "Event"
)

// WakesHeld is the --wakes value of a guard on Azure, Google Cloud or DigitalOcean: its wakes are rows in the held
// wakes table of its own store, fired by guard wake --due, or by serve's own ticker on DigitalOcean.
const WakesHeld = "held"

// The BAORI_TARGET values whose guard holds its wakes in its store.
const (
	TargetAzure        = "azure"
	TargetGoogle       = "gcp"
	TargetDigitalOcean = "digitalocean"
)

// TargetSetting is the setting that names the cloud a guard runs on.
const TargetSetting = "BAORI_TARGET"

// DueRun is the name the continue wake of a guard wake --due is armed after, as a due tick is of no one run.
const DueRun = "due"

// KeyHandler runs one keyed wake from its name alone.
type KeyHandler = func(ctx context.Context, name string) error

// Engine is what the keyed wakes reach in the engine: one branch of a parallel group, and one waitFor deadline.
type Engine interface {
	HandleBranch(ctx context.Context, name string) error
	WaitDue(ctx context.Context, name string) error
}

// Wakes is the keyed map every wakes.Handler of the guard takes: each branch of a parallel group in its own
// invocation, each waitFor deadline and the other handlers given, each logged with its run, wake and outcome.
func Wakes(logger *slog.Logger, e Engine, others ...map[string]KeyHandler) map[string]KeyHandler {
	keyed := map[string]KeyHandler{wakes.BranchPrefix: e.HandleBranch, wakes.WaitDeadlinePrefix: e.WaitDue}
	for _, other := range others {
		maps.Copy(keyed, other)
	}
	for prefix, h := range keyed {
		keyed[prefix] = logged(logger, h)
	}
	return keyed
}

// logged writes one line per keyed wake: its run, its name and how it ended, never an error's text. A branch wake
// this guard refuses answers handled, so Lambda does not deliver it again.
func logged(logger *slog.Logger, h KeyHandler) KeyHandler {
	return func(ctx context.Context, name string) error {
		err := h(ctx, name)
		outcome, level := keyedDone, slog.LevelInfo
		switch {
		case errors.Is(err, branchrun.ErrRefused):
			outcome, level, err = keyedRefused, slog.LevelWarn, nil
		case err != nil:
			outcome, level = keyedFailed, slog.LevelError
		}
		logger.LogAttrs(ctx, level, keyedLogged, slog.String("runId", runOfKeyed(name)), slog.String("wake", name),
			slog.String("outcome", outcome))
		return err
	}
}

// runOfKeyed is the run a keyed wake's name carries, empty when it carries none.
func runOfKeyed(name string) string {
	if keyed, ok := wakes.BranchOf(name); ok {
		return keyed.Run
	}
	if keyed, ok := wakes.WaitDeadlineOf(name); ok {
		return keyed.Run
	}
	if keyed, ok := wakes.ResumeOf(name); ok {
		return keyed.Run
	}
	run, _, _ := wakes.DeliveryOf(name)
	return run
}

// RunOfWake is the run a wake is of, read from its name or its step; a wake of no one run gives its own name, and a
// due tick the due name, which the continue wake is armed after.
func RunOfWake(wake wakes.Wake) string {
	if run := runOfKeyed(wake.Name); run != "" {
		return run
	}
	if wake.Step != nil {
		return wake.Step.Run
	}
	return cmp.Or(wake.Name, DueRun)
}

// BranchInvoker is the invocation seam each branch of a parallel group runs through: on Lambda an async invoke of the
// guard's own function, and nil anywhere else, so a server keeps every branch in one process. regionKey names the
// setting that holds the region.
func BranchInvoker(env func(string) string, regionKey string, clock scheduler.Clock) wakes.Invoker {
	if env(FunctionNameKey) == "" {
		return nil
	}
	return VersionInvoker(env, regionKey, clock)(env(FunctionVersionKey))
}

// VersionInvoker is the same async invoke of a published version named at each call, which a run that started on
// another version goes to.
func VersionInvoker(
	env func(string) string, regionKey string, clock scheduler.Clock,
) func(version string) wakes.Invoker {
	invoker := selfInvoker{function: env(FunctionNameKey), client: &call.Client{
		Settings: aws.From(env, env(regionKey)), Host: lambdaService, Service: lambdaService, Credentials: env,
		Clock: clock,
	}}
	return func(version string) wakes.Invoker {
		invoker.version = version
		return invoker
	}
}

// selfInvoker starts a wake as an async invoke of the exact published version of the guard's own function that the
// parent invocation runs, so a branch runs the same image as its run even while the live alias moves (a deploy or a
// rollback). It is signed with Signature Version 4 through the AWS endpoint seam; Lambda answers 202 and delivers it
// to that version, retrying a crash twice.
type selfInvoker struct {
	function string
	version  string
	client   *call.Client
}

// Invoke posts the wake as the event body.
func (i selfInvoker) Invoke(ctx context.Context, wake wakes.Wake) error {
	body, err := json.Marshal(wakes.Payload{
		Kind: wake.Kind, Name: wake.Name, At: wake.At.UTC().Format(time.RFC3339), Step: wake.Step,
	})
	if err != nil {
		return err
	}
	header := http.Header{}
	header.Set(InvocationHeader, invocationEvent)
	header.Set("Content-Type", "application/json")
	_, err = i.client.Do(ctx, call.Request{
		Method: http.MethodPost, Path: "/2015-03-31/functions/" + url.PathEscape(i.function) + "/invocations",
		Query: i.qualifier(), Header: header, Body: body,
	})
	if err != nil {
		return fmt.Errorf("guard: the wake %s was not started on the function %s: %w", wake.Name, i.function, err)
	}
	return nil
}

// qualifier names the version the parent runs, or nothing when Lambda did not say, which leaves the unqualified
// function.
func (i selfInvoker) qualifier() url.Values {
	if i.version == "" {
		return nil
	}
	return url.Values{"Qualifier": {i.version}}
}

// HeldTarget says whether the guard runs where its wakes are held in its own store.
func HeldTarget(env func(string) string) bool {
	switch env(TargetSetting) {
	case TargetAzure, TargetGoogle, TargetDigitalOcean:
		return true
	}
	return false
}

// JobStop is the stop signal of a guard wake in a job execution on Azure Container Apps or Google Cloud Run, where
// the cloud sends SIGTERM before it ends the execution; nil anywhere else, where no execution is ended under a run.
func JobStop(env func(string) string) (<-chan os.Signal, func()) {
	if !HeldTarget(env) {
		return nil, func() {}
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM)
	return stop, func() { signal.Stop(stop) }
}

// Waiter is an engine that says when no run is being driven.
type Waiter interface {
	Wait()
}

// WaitOrStop waits until no run is being driven, or the work's context ends at the stop signal, when the drives are
// left to the next execution.
func WaitOrStop(ctx context.Context, e Waiter) {
	idle := make(chan struct{})
	go func() {
		e.Wait()
		close(idle)
	}()
	select {
	case <-idle:
	case <-ctx.Done():
	}
}
