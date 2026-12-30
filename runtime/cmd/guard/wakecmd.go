package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"sync"
	"time"

	guardclock "github.com/baori-ai/baori/runtime/cmd/guard/clock"
	"github.com/baori-ai/baori/runtime/cmd/guard/deliverywire"
	"github.com/baori-ai/baori/runtime/cmd/guard/folderwire"
	"github.com/baori-ai/baori/runtime/cmd/guard/keyedwire"
	"github.com/baori-ai/baori/runtime/cmd/guard/phasehwire"
	"github.com/baori-ai/baori/runtime/cmd/guard/pinwire"
	"github.com/baori-ai/baori/runtime/cmd/guard/stopwire"
	"github.com/baori-ai/baori/runtime/cmd/guard/unblockwire"
	"github.com/baori-ai/baori/runtime/internal/controls"
	"github.com/baori-ai/baori/runtime/internal/controls/command"
	"github.com/baori-ai/baori/runtime/internal/controls/gateevent"
	"github.com/baori-ai/baori/runtime/internal/delivery"
	"github.com/baori-ai/baori/runtime/internal/drivers/jobrun"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/runlock"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/runfolder/retention"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/postgres"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/heldtable"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/held"
)

// wakesHeld is the --wakes value of a guard on Azure, Google Cloud or DigitalOcean: its wakes are rows in the held
// wakes table of its own store, fired by guard wake --due, or by serve's own ticker on DigitalOcean.
const wakesHeld = keyedwire.WakesHeld

// targetGoogle is the BAORI_TARGET value of a guard on Google Cloud.
const targetGoogle = keyedwire.TargetGoogle

// runWake is guard wake, the target an outside scheduler runs: it reads one wake, wires the guard as serve does without
// listening, handles the wake, waits for the runs it moved and exits; non-zero when the wake was refused or failed.
func runWake(ctx context.Context, args []string, in io.Reader, logger *slog.Logger) error {
	options, err := parseCommand(wakeCommandName, append([]string{"--wakes=" + wakesModeOf(osEnv)}, args...))
	if err != nil {
		return err
	}
	stop, unwire := keyedwire.JobStop(osEnv)
	defer unwire()
	s := serving{options: options, logger: logger, clock: guardclock.Guard(), stop: stop}
	if options.Due {
		_, err = handleWake(ctx, s, wakes.Wake{})
		return err
	}
	payload := []byte(options.Wake)
	if options.Wake == "" {
		payload, err = io.ReadAll(io.LimitReader(in, wakeInputLimit))
		if err != nil {
			return fmt.Errorf("guard wake: reading the wake: %w", err)
		}
	}
	if options.Wakes != wakesEventBridge && options.Wakes != wakesHeld {
		return errors.New("guard wake runs under --wakes eventbridge only, or held on a cloud install, as its wakes " +
			"come from outside the guard")
	}
	wake, err := wakes.Parse(payload)
	if err != nil {
		logger.Error("wake handled", slog.String("outcome", wakes.OutcomeRefused), slog.String("error", err.Error()))
		return fmt.Errorf("guard wake: %w", err)
	}
	_, err = handleWake(ctx, s, wake)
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
	s.holder = holderOf(s)
	stopped := false
	defer func() {
		finish := func() {
			e.Close()
			_ = opened.Close()
		}
		switch {
		case !stopped:
			finish()
		case s.left != nil:
			s.left(opened.Store, func() {
				e.Wait()
				finish()
			})
		}
	}()
	if err := startSlowTools(s, e, api); err != nil {
		return wakes.OutcomeFailed, err
	}
	handler := handlerOf(s, e, api)
	outcome, stopped, err := inExecution(ctx, s, wake, func(ctx context.Context) (string, error) {
		if s.options.Due {
			err := tickHeld(ctx, s, handler.Handle)
			keyedwire.WaitOrStop(ctx, e)
			return wakes.OutcomeSwept, err
		}
		outcome, err := handler.Handle(ctx, wake)
		waited(ctx, s, e)
		if err != nil {
			return outcome, fmt.Errorf("%w: %s: %w", errWakeRefused, outcome, err)
		}
		return outcome, nil
	})
	return outcome, err
}

// start reads the settings (the --licences folder, the server stores the subject erase reaches), checks where wakes
// are armed, opens the store, then wires the guard over it. serve and guard wake refuse
// --wakes eventbridge off the Postgres store before it.
func start(ctx context.Context, s *serving) (kept, *engine.Engine, *server.Server, error) {
	withSecrets(s)
	s.env = unblockwire.WithLicences(s.env, s.options.Licences)
	phasehwire.RegisterServerStores(s.env)
	armer, err := wakesOf(*s)
	if err != nil {
		return kept{}, nil, nil, err
	}
	s.wakes = armer
	if armer != nil && !s.waking {
		s.rearm = make(chan struct{}, 1)
	}
	opened, err := startStore(ctx, s)
	if err != nil {
		return kept{}, nil, nil, err
	}
	if err := startHeld(ctx, s); err != nil {
		_ = opened.Close()
		return kept{}, nil, nil, err
	}
	e, api, err := wire(ctx, *s)
	if err != nil {
		_ = opened.Close()
		return kept{}, nil, nil, err
	}
	return opened, e, api, nil
}

// outcomeContinued is the outcome of a wake whose job execution got the stop signal: the run is left for the next
// execution, which one continue wake starts.
const outcomeContinued = "continued"

// inExecution handles one wake inside a job execution (chief ruling OQ-O (c)). The execution's end is its job's
// timeout, given as --time-left, and the stop signal ends the work: the wake's run is saved with this process's lease
// let go, and exactly one continue wake is armed for when any lease this process renewed has lapsed, so the next
// execution resumes the run from its record. It says whether the stop signal came; with no stop signal wired, or no
// scheduler to arm a wake into, it runs the work as guard wake always did.
func inExecution(
	ctx context.Context, s serving, wake wakes.Wake, work func(ctx context.Context) (string, error),
) (string, bool, error) {
	if s.stop == nil || s.wakes == nil {
		outcome, err := work(ctx)
		return outcome, false, err
	}
	execution := jobrun.Execution{Started: nowOf(s)(), Timeout: s.options.TimeLeft, Stop: s.stop}
	var outcome string
	stopped := false
	continued := jobrun.Continue(freeLease(s), s.wakes, func() time.Time { return nowOf(s)().Add(runlock.Term) })
	err := execution.Drive(ctx, keyedwire.RunOfWake(wake), func(ctx context.Context) error {
		var err error
		outcome, err = work(ctx)
		return err
	}, func(ctx context.Context, runID string) error {
		stopped = true
		s.logger.Warn("the stop signal came, so the run is left for the next execution", slog.String("runId", runID),
			slog.String("wake", wake.Name), slog.String("outcome", outcomeContinued))
		return continued(ctx, runID)
	})
	if stopped {
		return outcomeContinued, true, err
	}
	return outcome, false, err
}

// freeLease saves the runs this execution drives for the next one: every running run's lease this process holds is
// let go, the wake's own run first, so the next execution need not wait for them to lapse. A lease another process
// holds is never freed, as only its holder may free it.
func freeLease(s serving) func(ctx context.Context, runID string) error {
	return func(_ context.Context, runID string) error {
		if s.kept == nil || s.holder == "" {
			return nil
		}
		runs, err := s.kept.Runs("")
		if err != nil {
			return err
		}
		ids := []string{runID}
		for _, run := range runs {
			if run.Status == store.RunRunning {
				ids = append(ids, run.ID)
			}
		}
		for _, id := range ids {
			if _, err := s.kept.FreeLease(store.LeaseRun, id, s.holder); err != nil {
				return err
			}
		}
		return nil
	}
}

// holderOf names this process's run leases: the one serving names, else a fresh one.
func holderOf(s serving) string {
	if s.holder != "" {
		return s.holder
	}
	return "guard_" + freshSecret()[:16]
}

// handlerOf is the wakes.Handler guard wake and the held wakes ticker fire wakes through.
func handlerOf(s serving, e *engine.Engine, api *server.Server) wakes.Handler {
	read := entries.NewSource(s.options.Entries).Read
	deliver := deliverywire.Keyed(deliveriesFrom(s, storeOf(s), loaded(read)))
	return wakes.Handler{
		Sweep: e, Starter: api.Scheduled(), Claims: storeOf(s), Scheduler: s.wakes, Now: nowOf(s), Logger: s.logger,
		Table: read, Keyed: keyedwire.Wakes(s.logger, e, deliver),
		Folders: retention.Sweep{
			Folder: runFoldersOf(s), Runs: storeOf(s), Now: nowOf(s),
			Pending: runFolderOf(s, storeOf(s), bookOf(s)).FinishPending, Least: leastDaysOf(s),
		},
	}
}

// leastDaysOf is how long a location gate said run folders are kept at the least, on the store the guard opened.
func leastDaysOf(s serving) func(context.Context) (int, error) {
	if s.kept == nil {
		return nil
	}
	return folderwire.Least(envOf(s), s.kept.Store)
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
	return keyedwire.BranchInvoker(envOf(s), keyRegion, s.clock)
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
	if s.held == nil || envOf(s)(keyedwire.TargetSetting) != keyedwire.TargetDigitalOcean {
		return
	}
	ticker := held.Ticker{Store: s.held, Fire: handlerOf(s, e, api).Handle, Now: nowOf(s), Logger: s.logger}
	owner.Go(func() { ticker.Loop(ctx, s.clock, held.Every) })
}

// wakesModeOf is the --wakes guard wake runs under unless told: held where the guard holds its wakes in its store,
// eventbridge anywhere else.
func wakesModeOf(env func(string) string) string {
	if keyedwire.HeldTarget(env) {
		return wakesHeld
	}
	return wakesEventBridge
}

// startHeld builds the held wakes table under --wakes held, and arms every wake into it.
func startHeld(ctx context.Context, s *serving) error {
	if s.options.Wakes != wakesHeld {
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

// controlsOf is the controls of a store, with the cap an emergency stop lowers when this guard runs on Lambda.
func controlsOf(s serving, held store.Store) (*controls.Service, error) {
	service, err := controls.New(held, s.clock)
	if err != nil {
		return nil, err
	}
	var parts stopwire.Parts
	if s.kept != nil {
		parts, _ = s.kept.months.(stopwire.Parts)
	}
	stopwire.Cap(service, parts, stopwire.Function{Env: envOf(s), RegionKey: keyRegion, Clock: s.clock}, held)
	return service, nil
}

// waited lets the runs a wake moved go to their end or checkpoint, then brings the cap of an emergency stop down.
func waited(ctx context.Context, s serving, e *engine.Engine) {
	keyedwire.WaitOrStop(ctx, e)
	settleCap(s)
}

// settleCap brings the cap of an emergency stop down once the wake's work is done and no run runs. A cap that could
// not be lowered is only logged: the flag holds the stop.
func settleCap(s serving) {
	service, err := controlsOf(s, storeOf(s))
	if err == nil {
		err = service.SettleCap()
	}
	if err != nil {
		s.logger.Warn("the capacity of the emergency stop was not lowered", slog.Any("error", err))
	}
}

// controlEventName is the subcommand of guard controls the runtime image's bootstrap runs for a control event.
const controlEventName = "event"

// errNoKeptStore refuses a control event on a store that ends with this process, where nothing would be in force.
var errNoKeptStore = errors.New("guard controls event: this guard keeps nothing, so no control can be in force; " +
	"declare a store in config/store.ts and build again")

// runControlEvent is guard controls event: it reads one control event of the location gate, wires the guard on its own
// store as guard wake does, without listening, does what the event asks and prints the answer. The bootstrap runs it
// only for a direct invoke of the function.
func runControlEvent(ctx context.Context, raw string, args []string, out io.Writer) error {
	event, err := gateevent.Read([]byte(raw))
	if err != nil {
		return fmt.Errorf("guard controls event: %w", err)
	}
	options, err := parseCommand(wakeCommandName, append([]string{"--wakes=" + wakesModeOf(osEnv)}, args...))
	if err != nil {
		return err
	}
	return controlEvent(ctx, serving{
		options: options, logger: slog.New(slog.NewTextHandler(os.Stderr, nil)), clock: guardclock.Guard(), waking: true,
	}, event, out)
}

func controlEvent(ctx context.Context, s serving, event gateevent.Event, out io.Writer) error {
	opened, e, _, err := start(ctx, &s)
	if err != nil {
		return err
	}
	defer func() {
		e.Close()
		_ = opened.Close()
	}()
	if opened.kind == storeMemory {
		return errNoKeptStore
	}
	service, err := controlsOf(s, opened.Store)
	if err != nil {
		return err
	}
	service.Effect(e.Effects())
	answer, err := command.Event(service, opened.Store, event)
	if parts, ok := any(opened.Store).(pinwire.Store); ok && err == nil {
		switch event.Control {
		case gateevent.SetFolders:
			answer, err = folderwire.Set(ctx, parts, s.options.Plans, event)
		case gateevent.ChoosePins:
			answer, err = pinwire.Choose(ctx, parts, e, event)
		case gateevent.ReadPins:
			answer, err = pinwire.Mark(ctx, parts, answer)
		}
	}
	if err != nil {
		return fmt.Errorf("guard controls event: %w", err)
	}
	return json.NewEncoder(out).Encode(answer)
}
