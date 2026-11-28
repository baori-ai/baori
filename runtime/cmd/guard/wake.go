package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	guardclock "github.com/baori-ai/baori/runtime/cmd/guard/clock"
	"github.com/baori-ai/baori/runtime/cmd/guard/compiled"
	"github.com/baori-ai/baori/runtime/cmd/guard/deliverywire"
	"github.com/baori-ai/baori/runtime/cmd/guard/storewire"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/callback"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/entrywait"
	"github.com/baori-ai/baori/runtime/internal/runfolder/retention"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/desktable"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/runtenant"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/eventbridge"
	"github.com/baori-ai/baori/runtime/internal/worker"
)

// The commands that read serve's flags, and where a guard keeps its time.
const (
	serveCommandName = "serve"
	wakeCommandName  = "wake"
	wakesInside      = "inside"
	wakesEventBridge = "eventbridge"
)

// The settings --wakes eventbridge reads from the guard's environment, here alone, until driver config replaces them.
const (
	keyRegion   = "AWS_REGION"
	keyEndpoint = "BAORI_DRIVERS_AWS_ENDPOINT"
	keyGroup    = "BAORI_WAKES_GROUP"
	keyTarget   = "BAORI_WAKES_TARGET_ARN"
	keyRole     = "BAORI_WAKES_ROLE_ARN"
)

const wakeInputLimit = 1 << 16

var errWakeRefused = errors.New("guard wake: the wake was not handled")

// wakesOf is where the guard arms its wakes: nowhere under --wakes inside, a test's recorder, or EventBridge Scheduler
// over the settings in the guard's environment, refused in one sentence naming each one missing.
func wakesOf(s serving) (wakes.Scheduler, error) {
	if s.options.wakes != wakesEventBridge {
		return nil, nil
	}
	if s.wakes != nil {
		return s.wakes, nil
	}
	env := s.env
	missing := []string{}
	for _, key := range []string{keyRegion, eventbridge.KeyAccess, eventbridge.KeySecret, keyGroup, keyTarget, keyRole} {
		if env(key) == "" {
			missing = append(missing, key)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("guard: --wakes eventbridge needs %s set in the guard's environment, and it arms nothing "+
			"until then", strings.Join(missing, ", "))
	}
	settings := eventbridge.Settings{
		Region: env(keyRegion), Endpoint: env(keyEndpoint), Group: env(keyGroup), TargetARN: env(keyTarget),
		RoleARN: env(keyRole), Env: env, Clock: s.clock,
	}
	driver, err := eventbridge.New(settings)
	if err != nil {
		return nil, fmt.Errorf("guard: %w", err)
	}
	s.logger.Info("the guard arms its wakes in EventBridge Scheduler", slog.String("endpoint", settings.EndpointOf()),
		slog.String("group", settings.Group))
	return driver, nil
}

// checkWakesStore refuses --wakes eventbridge on any store but Postgres: guard wake opens the store serve holds, which
// on --store memory is a store of its own and on the embedded file is locked while serve runs.
func checkWakesStore(s serving) error {
	if s.options.wakes != wakesEventBridge {
		return nil
	}
	command := serveCommandName
	if s.waking {
		command = wakeCommandName
	}
	if s.options.store == storeMemory {
		return fmt.Errorf("guard %s: --wakes eventbridge needs the Postgres store, and --store memory keeps a store "+
			"guard wake cannot reach; declare a Postgres store in config/store.ts and build again, or use --wakes inside",
			command)
	}
	_, found, err := readStoreConfig(s.options.storeConfig)
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("guard %s: --wakes eventbridge needs the Postgres store, and the embedded store file is "+
			"locked while serve runs, so guard wake could not open it; declare a Postgres store in config/store.ts "+
			"and build again, or use --wakes inside", command)
	}
	return nil
}

// startTimers runs the guard's own expiry sweep and schedule loop under --wakes inside and arms nothing; under
// --wakes eventbridge it runs no loop and arms a wake for every schedule and sync route and the daily sweep, and stops
// the guard when one is not armed, then re-arms them after each reload in a goroutine serve owns.
func startTimers(ctx context.Context, owner *sync.WaitGroup, s serving, e *engine.Engine, api *server.Server) error {
	if err := startSlowTools(s, e, api); err != nil {
		return err
	}
	if s.wakes == nil {
		owner.Go(func() { e.WatchExpiry(ctx) })
		owner.Go(func() { scheduler.New(s.clock, api.Scheduled()).Run(ctx) })
		s.logger.Info("the guard keeps its own time, so no wakes are armed")
		return nil
	}
	if err := wakes.ArmRoutes(ctx, s.wakes, api.Scheduled().Routes(), s.logger); err != nil {
		return fmt.Errorf("guard serve: --wakes eventbridge stopped the guard, as a wake was not armed: %w", err)
	}
	owner.Go(func() { rearmRoutes(ctx, s, api) })
	return nil
}

// watchRoutes asks serve to re-arm every route's wake after each reload of the entries, under --wakes eventbridge. It
// only signals, as a reload swaps the routes under the lock every run start waits on.
func watchRoutes(s serving, routes *entries.Source) {
	if s.rearm == nil {
		return
	}
	routes.Watch(func(*entries.Table) {
		select {
		case s.rearm <- struct{}{}:
		default:
		}
	})
}

// rearmRoutes re-arms every route's wake after each reload until serve stops. A wake not armed is logged with its
// route and name, and the guard goes on.
func rearmRoutes(ctx context.Context, s serving, api *server.Server) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.rearm:
			_ = wakes.ArmRoutes(ctx, s.wakes, api.Scheduled().Routes(), s.logger)
		}
	}
}

// runWake is guard wake, the target an outside scheduler runs: it reads one wake, wires the guard as serve does without
// listening, handles the wake, waits for the runs it moved and exits; non-zero when the wake was refused or failed.
func runWake(ctx context.Context, args []string, in io.Reader, logger *slog.Logger) error {
	options, err := parseCommand(wakeCommandName, append([]string{"--wakes=" + wakesEventBridge}, args...))
	if err != nil {
		return err
	}
	payload := []byte(options.wake)
	if options.wake == "" {
		payload, err = io.ReadAll(io.LimitReader(in, wakeInputLimit))
		if err != nil {
			return fmt.Errorf("guard wake: reading the wake: %w", err)
		}
	}
	if options.wakes != wakesEventBridge {
		return errors.New("guard wake runs under --wakes eventbridge only, as its wakes come from outside the guard")
	}
	wake, err := wakes.Parse(payload)
	if err != nil {
		logger.Error("wake handled", slog.String("outcome", wakes.OutcomeRefused), slog.String("error", err.Error()))
		return fmt.Errorf("guard wake: %w", err)
	}
	_, err = handleWake(ctx, serving{options: options, logger: logger, clock: guardclock.Guard()}, wake)
	return err
}

// handleWake refuses --wakes eventbridge off the Postgres store, then handles one wake.
func handleWake(ctx context.Context, s serving, wake wakes.Wake) (string, error) {
	s.waking = true
	if err := checkWakesStore(s); err != nil {
		return wakes.OutcomeFailed, err
	}
	return handleChecked(ctx, s, wake)
}

// handleChecked wires the guard and handles one wake, as guard wake does.
func handleChecked(ctx context.Context, s serving, wake wakes.Wake) (string, error) {
	s.waking = true
	opened, e, api, err := start(ctx, &s)
	if err != nil {
		return wakes.OutcomeFailed, err
	}
	defer func() { _ = opened.Close() }()
	defer e.Close()
	if err := startSlowTools(s, e, api); err != nil {
		return wakes.OutcomeFailed, err
	}
	handler := wakes.Handler{
		Sweep: e, Starter: api.Scheduled(), Claims: storeOf(s), Scheduler: s.wakes, Now: s.clock.Now, Logger: s.logger,
		Table: entries.NewSource(s.options.entries).Read,
		Keyed: deliverywire.Keyed(deliveriesFrom(s, storeOf(s), loaded(entries.NewSource(s.options.entries).Read))),
		Folders: retention.Sweep{
			Folder: runFoldersOf(s), Runs: storeOf(s), Now: s.clock.Now,
			Pending: runFolderOf(s, storeOf(s), bookOf(s)).FinishPending,
		},
	}
	outcome, err := handler.Handle(ctx, wake)
	e.Wait()
	if err != nil {
		return outcome, fmt.Errorf("%w: %s: %w", errWakeRefused, outcome, err)
	}
	return outcome, nil
}

// deliveriesOf is what run output deliveries read from the guard: the store, the scheduler armed (none under --wakes
// inside), the declarations as table gives them at send time, a secret by name through the secrets reader, the clock
// and the log.
func deliveriesOf(s serving, held store.Store, table func() *entries.Table) deliverywire.Inputs {
	return deliveriesFrom(s, held, func() (*entries.Table, error) { return table(), nil })
}

// deliveriesFrom is deliveriesOf over a read that can fail, whose error the deliver wake gives back so the scheduler
// runs it again.
func deliveriesFrom(s serving, held store.Store, read func() (*entries.Table, error)) deliverywire.Inputs {
	return deliverywire.Inputs{
		Store: held, Scheduler: s.wakes, Table: read, Secret: envOf(s), Now: nowOf(s), Logger: s.logger,
	}
}

// checkedWorker is the client of the guard's worker, after one health check that logs a worker not answering and
// goes on.
func checkedWorker(ctx context.Context, s serving) *worker.Client {
	client := worker.New(s.options.worker)
	compiled.CheckWorker(ctx, client, s.options.worker, s.logger)
	return client
}

// loaded is the table the entries file holds when it is read, re-read on each call. A file that does not exist is
// the empty table, so a removed declaration stops with a recorded failure; any other read error is given back, so a
// passing failure leaves the delivery for the scheduler's retry.
func loaded(read func() (*entries.Table, error)) func() (*entries.Table, error) {
	return func() (*entries.Table, error) {
		if table, err := read(); !errors.Is(err, fs.ErrNotExist) {
			return table, err
		}
		return &entries.Table{}, nil
	}
}

// deskOf opens the front desk with the store: its front_desk table on the embedded file and Postgres, and a desk in
// this process on --store memory.
func deskOf(s serving, held store.Store) frontdesk.Desk {
	if onAWS := storewire.AWSBackends(envOf(s), nowOf(s)).Desk; onAWS != nil {
		return onAWS
	}
	if table, ok := held.(interface {
		FrontDesk(now func() time.Time) *desktable.Table
	}); ok {
		return table.FrontDesk(nowOf(s))
	}
	return frontdesk.NewInside(nowOf(s))
}

// envOf is the guard's environment, the process's own when it is told none.
func envOf(s serving) func(string) string {
	if s.env == nil {
		return osEnv
	}
	return s.env
}

// tenantIn is the environment's tenant serve kept, or the default tenant when no store was kept, as tests that wire
// the guard do; never empty, so no front desk key is ever scoped under an empty tenant.
func tenantIn(s serving) string {
	if s.kept == nil || s.kept.tenant == "" {
		return runtenant.Default
	}
	return s.kept.tenant
}

// nowOf is the clock the guard reads, the system clock when it is told none.
func nowOf(s serving) func() time.Time {
	if s.clock == nil {
		return time.Now
	}
	return s.clock.Now
}

// invocationEnd is when the invocation guard wake runs in ends, as --time-left tells it; zero on a server, where no
// run splits for time.
func invocationEnd(s serving) time.Time {
	if s.options.timeLeft <= 0 {
		return time.Time{}
	}
	return nowOf(s)().Add(s.options.timeLeft)
}

// modelWebhooks takes each model connection's webhook at its own address, the connection's signing secret read by
// name through the secrets reader on each delivery, de-duplicated on the front desk and refused as stopped under Stop.
func modelWebhooks(s serving, e *engine.Engine) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		connection := r.PathValue("connection")
		name := callback.SecretName(connection)
		callback.Webhook{
			Connection: connection, Tenant: tenantIn(s), Desk: deskIn(s), Provider: e.Callbacks(), Answer: e.AnswerCallback,
			Verdict: e.Effects().TicketVerdict, Now: nowOf(s), Logger: s.logger,
			Secret: func() (string, error) {
				if secret := s.env(name); secret != "" {
					return secret, nil
				}
				return "", fmt.Errorf("the model webhook secret %s is not set", name)
			},
		}.ServeHTTP(w, r)
	})
}

// deskIn gives the front desk serve opened, or one in this process when none was, as tests that wire the guard do.
func deskIn(s serving) frontdesk.Desk {
	if s.kept == nil || s.kept.desk == nil {
		return frontdesk.NewInside(nowOf(s))
	}
	return s.kept.desk
}

// checkServe refuses a --mode, --wait-cap, --page-size, --lanes, --wakes or address serve cannot run with.
func checkServe(options serveOptions) error {
	if options.mode != engine.ModeFakes && options.mode != engine.ModeLive {
		return fmt.Errorf("guard serve: --mode is fakes or live, found %q", options.mode)
	}
	if options.waitCap <= 0 || options.waitCap > entrywait.Ceiling {
		return fmt.Errorf("guard serve: --wait-cap is more than 0s and at most %s, found %s", entrywait.Ceiling,
			options.waitCap)
	}
	if options.pageSize < 0 {
		return fmt.Errorf("guard serve: --page-size is 0 or more, found %d", options.pageSize)
	}
	if _, err := compiled.Lanes(options.lanes); err != nil {
		return fmt.Errorf("guard serve: %w", err)
	}
	if err := checkWakes(options); err != nil {
		return err
	}
	return checkAddr(options)
}

// checkWakes refuses a --wakes that is not inside or eventbridge, and --dev beside --allow-remote or eventbridge.
func checkWakes(options serveOptions) error {
	if options.wakes != wakesInside && options.wakes != wakesEventBridge {
		return fmt.Errorf("guard serve: --wakes is inside or eventbridge, found %q", options.wakes)
	}
	if options.dev && (options.allowRemote || options.wakes != wakesInside) {
		return errors.New("guard serve: --dev is for baori dev on this machine, never with --allow-remote or --wakes")
	}
	return nil
}
