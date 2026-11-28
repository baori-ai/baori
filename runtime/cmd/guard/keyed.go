package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/guard/deliverywire"
	"github.com/baori-ai/baori/runtime/internal/delivery"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/runfolder/retention"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store/postgres"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/heldtable"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/held"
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
	keyFunctionName = "AWS_LAMBDA_FUNCTION_NAME"
	// keyFunctionVersion is the published version of the function this invocation runs, which Lambda sets.
	keyFunctionVersion = "AWS_LAMBDA_FUNCTION_VERSION"
	lambdaService      = "lambda"
	invocationHeader   = "X-Amz-Invocation-Type"
	invocationEvent    = "Event"
)

// wakesHeld is the --wakes value of a guard on Azure, Google Cloud or DigitalOcean: its wakes are rows in the held
// wakes table of its own store, fired by guard wake --due, or by serve's own ticker on DigitalOcean.
const wakesHeld = "held"

// The BAORI_TARGET values whose guard holds its wakes in its store.
const (
	targetAzure        = "azure"
	targetGoogle       = "gcp"
	targetDigitalOcean = "digitalocean"
)

// keyHandler runs one keyed wake from its name alone.
type keyHandler = func(ctx context.Context, name string) error

// keyedEngine is what the keyed wakes reach in the engine: one branch of a parallel group, and one waitFor deadline.
type keyedEngine interface {
	HandleBranch(ctx context.Context, name string) error
	WaitDue(ctx context.Context, name string) error
}

// keyedWakes is the keyed map every wakes.Handler of the guard takes: each branch of a parallel group in its own
// invocation, each waitFor deadline and the delivery handlers given, each logged with its run, wake and outcome.
func keyedWakes(logger *slog.Logger, e keyedEngine, deliver map[string]keyHandler) map[string]keyHandler {
	keyed := map[string]keyHandler{wakes.BranchPrefix: e.HandleBranch, wakes.WaitDeadlinePrefix: e.WaitDue}
	maps.Copy(keyed, deliver)
	for prefix, h := range keyed {
		keyed[prefix] = logged(logger, h)
	}
	return keyed
}

// logged writes one line per keyed wake: its run, its name and how it ended, never an error's text. A branch wake
// this guard refuses answers handled, so Lambda does not deliver it again.
func logged(logger *slog.Logger, h keyHandler) keyHandler {
	return func(ctx context.Context, name string) error {
		err := h(ctx, name)
		outcome, level := keyedDone, slog.LevelInfo
		switch {
		case errors.Is(err, engine.ErrBranchRefused):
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
	run, _, _ := wakes.DeliveryOf(name)
	return run
}

// handlerOf is the wakes.Handler guard wake and the held wakes ticker fire wakes through.
func handlerOf(s serving, e *engine.Engine, api *server.Server) wakes.Handler {
	read := entries.NewSource(s.options.entries).Read
	deliver := deliverywire.Keyed(deliveriesFrom(s, storeOf(s), loaded(read)))
	return wakes.Handler{
		Sweep: e, Starter: api.Scheduled(), Claims: storeOf(s), Scheduler: s.wakes, Now: nowOf(s), Logger: s.logger,
		Table: read, Keyed: keyedWakes(s.logger, e, deliver),
		Folders: retention.Sweep{
			Folder: runFoldersOf(s), Runs: storeOf(s), Now: nowOf(s),
			Pending: runFolderOf(s, storeOf(s), bookOf(s)).FinishPending,
		},
	}
}

// ownerRoutes is a server that names the caller of an owner's route.
type ownerRoutes interface {
	Owner(r *http.Request) (string, bool)
}

// withResend gives the server with the owner's delivery resend route mounted behind the owner check, with no step-up,
// when deliveries are wired with a scheduler.
func withResend(api *server.Server, delivered deliverywire.Wired) *server.Server {
	if owners, ok := any(api).(ownerRoutes); ok && delivered.Resend != nil {
		api.Mount(delivery.ResendPattern, delivered.Resend(owners.Owner))
	}
	return api
}

// branchWakesOf is the invocation seam each branch of a parallel group runs through: on Lambda an async invoke of the
// guard's own function, and nil anywhere else, so a server keeps every branch in one process.
func branchWakesOf(s serving) wakes.Invoker {
	env := envOf(s)
	function := env(keyFunctionName)
	if function == "" {
		return nil
	}
	return selfInvoker{function: function, version: env(keyFunctionVersion), client: &call.Client{
		Settings: aws.From(env, env(keyRegion)), Host: lambdaService, Service: lambdaService, Credentials: env,
		Clock: s.clock,
	}}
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
	header.Set(invocationHeader, invocationEvent)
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

// heldTarget says whether the guard runs where its wakes are held in its own store.
func heldTarget(env func(string) string) bool {
	switch env("BAORI_TARGET") {
	case targetAzure, targetGoogle, targetDigitalOcean:
		return true
	}
	return false
}

// tableParts is a SQL store that gives the parts a table of its own is built on.
type tableParts interface {
	TableParts() (*sql.DB, func(context.Context, bool, func(*sql.Tx) error) error, func(string) string)
}

// heldOf builds the held wakes table on the store serve opened, made once on a cloud install, and gives it with the
// scheduler that arms wakes into it.
func heldOf(ctx context.Context, s serving) (*heldtable.Table, wakes.Scheduler, error) {
	var parts tableParts
	if s.kept != nil {
		parts, _ = s.kept.months.(tableParts)
	}
	if parts == nil {
		return nil, nil, errors.New("guard: --wakes held needs the embedded or Postgres store, as its wakes are rows " +
			"in the store; declare a store in config/store.ts and build again")
	}
	db, tx, q := parts.TableParts()
	dialect := heldtable.Embedded(db, tx, q)
	if s.kept.kind == postgres.Name {
		dialect = heldtable.Postgres(db, tx, q)
	}
	table := heldtable.New(dialect)
	if err := table.Ensure(ctx); err != nil {
		return nil, nil, fmt.Errorf("guard: %w", err)
	}
	return table, held.Scheduler{Store: table, Now: nowOf(s)}, nil
}

// tickHeld fires every held wake that is due once, as guard wake --due does, and logs the tally.
func tickHeld(ctx context.Context, s serving, fire held.Fire) error {
	tally, err := held.Ticker{Store: s.held, Fire: fire, Now: nowOf(s), Logger: s.logger}.Tick(ctx)
	s.logger.Info("held wakes fired", slog.Any("tally", tally))
	if err != nil {
		return fmt.Errorf("guard wake --due: %w", err)
	}
	return nil
}

// startHeldTicker fires the held wakes every minute in serve on DigitalOcean, where the one always-on process is the
// only one that runs; Azure and Google Cloud fire them from their due job.
func startHeldTicker(ctx context.Context, owner *sync.WaitGroup, s serving, e *engine.Engine, api *server.Server) {
	if s.held == nil || envOf(s)("BAORI_TARGET") != targetDigitalOcean {
		return
	}
	ticker := held.Ticker{Store: s.held, Fire: handlerOf(s, e, api).Handle, Now: nowOf(s), Logger: s.logger}
	owner.Go(func() { ticker.Loop(ctx, s.clock, held.Every) })
}

// wakesModeOf is the --wakes guard wake runs under unless told: held where the guard holds its wakes in its store,
// eventbridge anywhere else.
func wakesModeOf(env func(string) string) string {
	if heldTarget(env) {
		return wakesHeld
	}
	return wakesEventBridge
}

// startHeld builds the held wakes table under --wakes held, and arms every wake into it.
func startHeld(ctx context.Context, s *serving) error {
	if s.options.wakes != wakesHeld {
		return nil
	}
	table, scheduler, err := heldOf(ctx, *s)
	if err != nil {
		return err
	}
	s.held = table
	if s.wakes == nil {
		s.wakes = scheduler
	}
	if !s.waking {
		s.rearm = make(chan struct{}, 1)
	}
	return nil
}
