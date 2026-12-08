package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	guardclock "github.com/baori-ai/baori/runtime/cmd/guard/clock"
	"github.com/baori-ai/baori/runtime/cmd/guard/compiled"
	"github.com/baori-ai/baori/runtime/cmd/guard/cryptowire"
	"github.com/baori-ai/baori/runtime/cmd/guard/deliverywire"
	"github.com/baori-ai/baori/runtime/cmd/guard/framewire"
	"github.com/baori-ai/baori/runtime/cmd/guard/keyedwire"
	"github.com/baori-ai/baori/runtime/cmd/guard/unblockwire"
	"github.com/baori-ai/baori/runtime/internal/engine/slice"
	"github.com/baori-ai/baori/runtime/internal/learning/licence"
	memorywire "github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/tickets"

	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/entrywait"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/secrets"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/checkpoints"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/heldtable"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/worker"
)

const (
	headerTimeout   = 5 * time.Second
	shutdownTimeout = 5 * time.Second
	// keyChangeEvery is how often the guard checks whether a key fell due, moves sealed values and retires old keys.
	keyChangeEvery = time.Hour
)

// serveOptions is what `guard serve` was told.
type serveOptions struct {
	addr        string
	plans       string
	entries     string
	keys        string
	connections string
	tools       string
	worker      string
	mode        string
	allowRemote bool
	view        string
	samples     string
	models      string
	modelsLive  bool
	spend       string
	approvers   string
	console     string
	store       string
	storeConfig string
	// runFolders is the directory of the run folders; empty is runs/ beside the embedded store file.
	runFolders string
	waitCap    time.Duration
	wakes      string
	wake       string
	// due is guard wake --due: fire every held wake that is due once, with no wake read.
	due bool
	// timeLeft is how long the invocation guard wake runs in has left, as its caller tells it; none on a server.
	timeLeft time.Duration
	// secrets is the folder of one file per secret read before the environment; BAORI_SECRETS_DIR when empty.
	secrets string
	// pageSize caps every page a loop reads, a list in hand and a read tool with a page size field; zero caps none.
	pageSize int
	// lanes is how a for each loop's lanes run: policy, in-order or shuffled (section 7, B17).
	lanes string
	// licences is the folder the store agents' licences are held in, one <agent>.json each (AF-D169);
	// BAORI_LICENCE_DIR when empty.
	licences string
	// dev is set only by baori dev: Momo's licence check allows it without a grant (licence.ModeDev).
	dev bool
	// agent and scaleInput are guard scale's: the agent to run, and its scale/<agent>.json.
	agent      string
	scaleInput string
}

func parseServe(args []string) (serveOptions, error) {
	return parseCommand(serveCommandName, args)
}

// parseCommand reads the flags of guard serve, or of guard wake, which takes the same flags and the wake.
func parseCommand(name string, args []string) (serveOptions, error) {
	var options serveOptions
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	serveFlags(flags, &options)
	takes := "--wakes and --allow-remote"
	if name == serveCommandName {
		takes = "--wakes, --allow-remote and --parent-pid"
	}
	if name == wakeCommandName {
		flags.StringVar(&options.wake, "wake", "", "the wake as JSON, read from standard input when empty")
		flags.DurationVar(&options.timeLeft, "time-left", 0, "how long this invocation has left, none when zero")
		flags.BoolVar(&options.due, "due", false, "fire every held wake that is due once, under --wakes held")
		takes = "--wakes, --allow-remote, --wake, --time-left and --due"
	}
	if name == scaleCommandName {
		flags.StringVar(&options.agent, "agent", "", "the agent the scale test runs")
		flags.StringVar(&options.scaleInput, "input", "", "the agent's scale/<agent>.json")
		takes = "--wakes, --allow-remote, --agent and --input"
	}
	if err := flags.Parse(args); err != nil {
		return options, fmt.Errorf(
			"guard %s: %w, it takes --addr, --plans, --entries, --keys, --connections, --tools, --worker, --mode, --view, "+
				"--samples, --models, --models-live, --spend, --approvers, --console, --store, --store-config, --wait-cap, "+
				"--secrets, --page-size, --lanes, --licences, --dev, %s",
			name, err, takes)
	}
	if flags.NArg() > 0 {
		return options, fmt.Errorf("guard %s takes no arguments, found %q", name, flags.Arg(0))
	}
	return options, checkServe(options)
}

func serveFlags(flags *flag.FlagSet, options *serveOptions) {
	flags.StringVar(&options.addr, "addr", "127.0.0.1:4317", "address to listen on")
	flags.StringVar(&options.plans, "plans", ".baori/plans", "directory of compiled plans")
	flags.StringVar(&options.entries, "entries", ".baori/entries.json", "the compiled ways in")
	flags.StringVar(&options.keys, "keys", ".baori/keys.json", "the hashed api keys")
	flags.StringVar(&options.connections, "connections", ".baori/connections.json", "the compiled connections")
	flags.StringVar(&options.tools, "tools", ".baori/tools.json", "the compiled connector tools")
	flags.StringVar(&options.worker, "worker", "http://127.0.0.1:4318", "address of the worker")
	flags.StringVar(&options.mode, "mode", engine.ModeFakes, "fakes or live")
	flags.StringVar(&options.view, "view", "", "folder of the built view")
	flags.StringVar(&options.samples, "samples", "", "folder of sample inputs, for development")
	flags.StringVar(&options.models, "models", ".baori/models.json", "the compiled models")
	flags.BoolVar(&options.modelsLive, "models-live", false, "call the models AI steps name, tools stay as the mode says")
	flags.StringVar(&options.spend, "spend", ".baori/spend.jsonl",
		"the month spend file of a guard on --store memory with --models-live; a durable store keeps it in its tables")
	flags.StringVar(&options.approvers, "approvers", ".baori/approvers.json", "who may answer from a channel")
	flags.StringVar(&options.console, "console", "", "the console address a card's run page link opens")
	flags.StringVar(&options.store, "store", embedded.DefaultPath, "the store file, or memory to keep nothing")
	flags.StringVar(&options.storeConfig, "store-config", ".baori/store.json", "the compiled store choice")
	flags.StringVar(&options.runFolders, "run-folders", "",
		"the directory of the run folders, runs/ beside the store file when empty")
	flags.BoolVar(&options.allowRemote, "allow-remote", false, "allow listening on a non-loopback address")
	flags.DurationVar(&options.waitCap, "wait-cap", entrywait.DefaultCap, "the longest a caller asking to wait waits")
	flags.StringVar(&options.wakes, "wakes", wakesInside, "inside keeps time in the guard, eventbridge arms wakes outside")
	flags.StringVar(&options.secrets, "secrets", "", "the folder of one file per secret, read before the environment")
	flags.IntVar(&options.pageSize, "page-size", 0, "the most items in one page a loop reads, none when zero")
	flags.StringVar(&options.licences, "licences", "",
		"the folder of the store agents' licences, BAORI_LICENCE_DIR when empty")
	flags.BoolVar(&options.dev, "dev", false, "baori dev only: Momo runs without a licence grant, never on a remote guard")
	flags.StringVar(&options.lanes, "lanes", slice.LanesPolicy,
		"policy, in-order or shuffled: how each loops run their lanes")
}

func runServe(ctx context.Context, args []string) error {
	options, err := parseServe(args)
	if err != nil {
		return err
	}
	if err := cryptowire.Check(os.Getenv); err != nil {
		return fmt.Errorf("guard serve: %w", err)
	}
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", options.addr)
	if err != nil {
		return fmt.Errorf("guard serve: listening on %s: %w", options.addr, err)
	}
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	return serve(ctx, listener, serving{options: bound(options, listener), logger: logger})
}

// serving is what serve needs besides its context and listener.
type serving struct {
	options serveOptions
	logger  *slog.Logger
	// clock is the time the engine, the door and the scheduler read. Nil is the system clock.
	clock scheduler.Clock
	// env reads a secret by name through the secrets reader once withSecrets ran. Nil is the process environment.
	env func(string) string
	// secrets is the reader every secret goes through: the --secrets folder first, then env, cached for 5 minutes.
	secrets *secrets.Reader
	// kept is the store serve opened. Nil keeps everything in memory, as tests that wire the guard do.
	kept *kept
	// wakes arms wakes outside the guard under --wakes eventbridge. A test sets its recorder; nil builds the driver.
	wakes wakes.Scheduler
	// waking is set for guard wake, which handles one wake beside a guard that may be serving.
	waking bool
	// slices is the slice policy every run is held to, as guard scale holds them to test-fast; nil is each plan's.
	slices slice.Policy
	// minted is told each slow tool ticket made, as guard scale answers it early. It may be nil.
	minted func(tickets.Ref)
	// checkpointed wraps the checkpoint book, as guard scale holds a loop at its first checkpoint mid-loop to kill it
	// there. It may be nil.
	checkpointed func(checkpoints.Book) checkpoints.Book
	// rearm tells serve's arming goroutine that the routes were reloaded, under --wakes eventbridge or held.
	rearm chan struct{}
	// held is the held wakes table of the store under --wakes held; nil otherwise.
	held *heldtable.Table
	// fence is what every delivery attempt leaves through; the zero fence resolves and checks as production does.
	fence connections.Fence
	// stop is the stop signal of guard wake in a job execution, SIGTERM in production and a test's channel; nil
	// elsewhere.
	stop <-chan os.Signal
	// holder names this process's run leases; empty gives each start a fresh one.
	holder string
	// left is given the store and what finishes the drives a stop signal left running; nil in production, where the
	// process ends.
	left func(held store.Store, finish func())
	// licenceClock is the one licence clock; a caller that runs the connector's licence feed in this process hands the
	// clock it gave the feed. Nil builds one over the guard's clock, kept in the licence folder.
	licenceClock *licence.Clock
	// crypto is the started cryptography: the suite with the customer's stricter setting, the key store and the
	// recorded agreements. Nil until serve starts it; guard wake starts its own.
	crypto *cryptowire.Wired
}

// wire builds the guard: the store, the hub, the worker client, the engine and the API over them.
func wire(ctx context.Context, s serving) (*engine.Engine, *server.Server, error) {
	table, p, err := partsOf(ctx, &s)
	if err != nil {
		return nil, nil, err
	}
	client, held, routes := checkedWorker(ctx, s), peersHeld(s), loadEntries(s)
	hub, tools := events.NewHub(), compiled.Tools(s.options.tools, s.options.mode == engine.ModeLive, s.logger)
	memoryStore, live, book := storeOf(s), connectorOf(ctx, s, table, tools, held, p.testEnv), bookOf(s)
	phase, phaseErr := phaseOf(s, memoryStore, p, table, tools, live)
	memoryStore, tools, live = overPhase(phase, memoryStore, tools, live)
	delivered, sendErr := deliverywire.Build(deliveriesOf(s, memoryStore, routes.Table))
	cards, people := channelsOf(s, table, memoryStore), approvers.File{Path: s.options.approvers}
	folders := finishedErasures(ctx, s, runFolderOf(s, memoryStore, book), memoryStore)
	e := engine.New(phase.Replays(withSignIns(unblocked(engine.Options{
		Store: delivered.Store, Workers: engine.NewWorkers(s.options.worker, client), Hub: hub, Mode: s.options.mode,
		Clock: s.clock, Logger: s.logger, Connections: table, Tools: tools, Connector: live, Wakes: s.wakes, Slices: s.slices,
		Models: p.live, Spend: p.spend, Channels: cards, Memory: p.memory, Knowledge: p.knowledge, Approvers: people,
		Controls: p.controls, InvocationEnd: invocationEnd(s), Checkpoints: book, Admit: p.testEnv.AdmitRun,
		RunFolders: folders, Lanes: lanesOf(s.options), PageSize: s.options.pageSize, BranchWakes: branchWakesOf(s),
	}, s), s, table)))
	plans := server.NewPlans(os.DirFS(s.options.plans), e.Check)
	p.controls.Effect(e.Effects())
	front, trusted := frontOf(s, memoryStore, hintFetcher(live, tools))
	extra, extraErr := extraOf(ctx, s, memoryStore, hub, e, trusted, held, p.testEnv)
	if err := errors.Join(compiled.Reloaded(plans), refuseOpenRemote(s, routes), extraErr, phaseErr, sendErr); err != nil {
		e.Close()
		return nil, nil, err
	}
	api := server.New(server.Options{
		Entries: routes, Clock: s.clock, Env: s.env, Door: front, Console: trusted.console, Approvers: people,
		Engine: e, Store: memoryStore, Hub: hub, Plans: plans, Logger: s.logger, AllowRemote: s.options.allowRemote,
		View: viewOf(s.options.view), Mode: s.options.mode, Samples: samplesOf(s.options.samples), ModelsLive: p.live != nil,
		NewWorker: func(address string) engine.Worker { return worker.New(address) },
		Answers:   cards.Desk(e, people), WaitCap: s.options.waitCap,
		Subjects:   phased(subjectsOf(s, memoryStore, p, folders, book), phase),
		PaneOrigin: paneOriginOf(trusted.console), SignIns: signInRoutes(s, table), Controls: p.controls, Notes: folders,
		Syncs: withRuns(syncsOf(s, plans, p, sourcesOf(s, table, tools)), memoryStore, book, e),
		Reach: reachOf(s, table, tools), StepUp: trusted.gate, Broadcast: extra.Broadcast,
	})
	mountRest(s, api, extra, phase, front, routes, plans, e)
	return e, withResend(api, delivered), nil
}

// withSignIns lets a fakes engine refuse a person whose sign-in was withdrawn. Live, or with no sign-in service,
// SignIns stays a nil interface, never a typed nil, so the engine never asks through one.
func withSignIns(o engine.Options, s serving, table *connections.Table) engine.Options {
	if s.options.mode != engine.ModeFakes {
		return o
	}
	if service := signInsOf(s, table); service != nil {
		o.SignIns = service
	}
	return o
}

// unblocked sets what Egret's applied settings and the store agents' licences do to runs (AC-91), over the one licence
// clock and the environment this guard serves (see unblockwire).
func unblocked(o engine.Options, s serving) engine.Options {
	env := envOf(s)
	return unblockwire.Apply(o, unblockwire.Inputs{
		Env: env, Environment: env(framewire.PeersEnvironment), Dev: s.options.dev, Logger: s.logger,
		Clock: licenceClockOf(s, env),
	})
}

// licenceClockOf is the one licence clock: the one the caller handed, or one over the guard's clock kept in the
// licence folder, so a restart with the server clock set back never revives an expired licence.
func licenceClockOf(s serving, env func(string) string) *licence.Clock {
	if s.licenceClock != nil {
		return s.licenceClock
	}
	return licence.NewClock(s.clockNow(), licence.FolderFrom(env).Dir)
}

// testEnvOf reads the guard's test environment (ruling 9): with BAORI_HELD_DIR set, mail leaves only inside the reach
// of the verified policy feed, each run asks the day's ceiling first, and the held messages are purged at seven days
// each hour until the guard stops. Unset, it is nil and the guard is untouched.
func testEnvOf(ctx context.Context, s serving) (*framewire.TestEnv, error) {
	testEnv, err := framewire.NewTestEnv(framewire.Inputs{Env: s.env, Now: s.clockNow(), Logger: s.logger}, nil)
	if err != nil {
		return nil, err
	}
	go testEnv.Purging(ctx, nil)
	return testEnv, nil
}

// serve refuses --wakes eventbridge off the Postgres store, then serves.
func serve(ctx context.Context, listener net.Listener, s serving) error {
	if s.options.wakes == wakesInside && keyedwire.HeldTarget(envOf(s)) {
		s.options.wakes = wakesHeld
	}
	if err := checkWakesStore(s); err != nil {
		_ = listener.Close()
		return err
	}
	return serveChecked(ctx, listener, s)
}

// serveChecked answers until the context ends, then shuts down gracefully: requests finish, streams end, runs stop.
func serveChecked(ctx context.Context, listener net.Listener, s serving) error {
	if s.clock == nil {
		s.clock = guardclock.Guard()
	}
	opened, e, api, crypto, err := startServing(ctx, &s)
	if err != nil {
		_ = listener.Close()
		return err
	}
	defer func() { _ = opened.Close() }()
	defer e.Close()
	var owner sync.WaitGroup
	defer owner.Wait()
	watching, stopWatching := context.WithCancel(ctx)
	defer stopWatching()
	owner.Go(func() { _ = api.Broadcasting(watching) })
	if err := startTimers(watching, &owner, s, e, api); err != nil {
		_ = listener.Close()
		return err
	}
	startTickers(watching, &owner, s, crypto, opened.records, func() { startHeldTicker(watching, &owner, s, e, api) })
	web := &http.Server{
		Handler:           guardclock.WithTestRoutes(s.clock, api.Handler()),
		ReadHeaderTimeout: headerTimeout,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	serveErr := make(chan error, 1)
	owner.Go(func() { serveErr <- web.Serve(listener) })
	s.logger.Info("the guard is serving",
		slog.String("addr", listener.Addr().String()), slog.String("mode", s.options.mode))
	select {
	case err := <-serveErr:
		return fmt.Errorf("guard serve: %w", err)
	case <-ctx.Done():
	}
	bounded, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := web.Shutdown(bounded); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("guard serve: shutting down: %w", err)
	}
	return nil
}

// startServing starts the guard's cryptography, then the store and the engine, refuses a key folder that lacks a key
// stored data names, and serves the crypto routes.
func startServing(ctx context.Context, s *serving) (kept, *engine.Engine, *server.Server, *cryptowire.Wired, error) {
	crypto, err := startCrypto(ctx, s)
	if err != nil {
		return kept{}, nil, nil, nil, err
	}
	opened, e, api, err := start(ctx, s)
	if err != nil {
		return kept{}, nil, nil, nil, err
	}
	if err := crypto.Verify(ctx, opened.records); err != nil {
		e.Close()
		_ = opened.Close()
		return kept{}, nil, nil, nil, fmt.Errorf("guard serve: %w", err)
	}
	mountCrypto(*s, api)
	return opened, e, api, crypto, nil
}

// startCrypto starts the guard's cryptography once, before the store and the engine: the suite with the customer's
// stricter setting from the compiled plans (a weaker one refuses start-up in its sentence), the agreement recorder and
// the key store beside the store file, with the environment's memory keys imported.
func startCrypto(ctx context.Context, s *serving) (*cryptowire.Wired, error) {
	if s.crypto != nil {
		return s.crypto, nil
	}
	withSecrets(s)
	crypto, err := cryptowire.Start(ctx, cryptowire.Config{
		Env: s.env, StateDir: cryptoStateDir(s.options), Plans: s.options.plans, Now: s.clockNow(), Log: s.logger,
	})
	if err != nil {
		return nil, fmt.Errorf("guard serve: %w", err)
	}
	egret.SetStricter(crypto.Strict) // version agreement holds every sender to the customer's floor (FR-35)
	s.crypto = crypto
	return crypto, nil
}

// cryptoStateDir is where the guard keeps its keys and the agreements its connections made: crypto/ beside the store
// file, which .gitignore lists; none on a guard on --store memory, which keeps both in memory.
func cryptoStateDir(o serveOptions) string {
	if o.store == "" || o.store == storeMemory {
		return ""
	}
	return filepath.Join(filepath.Dir(filepath.Clean(o.store)), "crypto")
}

// startTickers starts the held wakes ticker, then the key changes: it runs the key change schedule, the re-lock sweep
// and retirement every hour on a guard that keeps memory records, until the guard stops.
func startTickers(
	ctx context.Context, owner *sync.WaitGroup, s serving, crypto *cryptowire.Wired, records memorywire.Driver,
	held func(),
) {
	held()
	if crypto == nil || records == nil {
		return
	}
	targets := cryptowire.Targets(s.options.plans)
	owner.Go(func() { crypto.Run(ctx, records, targets, keyChangeEvery) })
}

// mountCrypto serves the crypto report (GET /api/crypto, read only) and the presence-gated key export (POST
// /api/crypto/export-keys) to a caller with full access: the operator key, a console operator or the dev key.
func mountCrypto(s serving, api *server.Server) {
	if s.crypto == nil {
		return
	}
	var records memorywire.Driver
	if s.kept != nil {
		records = s.kept.records
	}
	feed := framewire.NewPolicyFeed(framewire.Inputs{Env: envOf(s), Now: s.clockNow(), Logger: s.logger})
	policy := func() (contract.TrustPolicy, bool) {
		verified, ok := feed.Current()
		return verified.Policy, ok
	}
	api.Mount("GET /api/crypto", adminOnly(api, s.crypto.ReportHandler(records)))
	api.Mount("POST /api/crypto/export-keys",
		adminOnly(api, s.crypto.ExportHandler(cryptowire.PolicyPresence(policy))))
}

// adminOnly refuses a caller without full access in one sentence.
func adminOnly(api *server.Server, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, full := api.Owner(r); !full {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, `{"error":"the crypto routes need the operator key or a console operator"}`+"\n")
			return
		}
		next.ServeHTTP(w, r)
	})
}
