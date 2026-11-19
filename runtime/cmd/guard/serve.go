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
	"sync"
	"time"

	guardclock "github.com/baori-ai/baori/runtime/cmd/guard/clock"
	"github.com/baori-ai/baori/runtime/internal/engine/slice"
	"github.com/baori-ai/baori/runtime/internal/tickets"

	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/entrywait"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/secrets"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/checkpoints"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/worker"
)

const (
	headerTimeout   = 5 * time.Second
	shutdownTimeout = 5 * time.Second
	healthTimeout   = 2 * time.Second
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
	// timeLeft is how long the invocation guard wake runs in has left, as its caller tells it; none on a server.
	timeLeft time.Duration
	// secrets is the folder of one file per secret read before the environment; BAORI_SECRETS_DIR when empty.
	secrets string
	// pageSize caps every page a loop reads, a list in hand and a read tool with a page size field; zero caps none.
	pageSize int
	// lanes is how a for each loop's lanes run: policy, in-order or shuffled (section 7, B17).
	lanes string
	// agent and scaleInput are guard scale's: the agent to run, and its scale/<agent>.json.
	agent      string
	scaleInput string
}

// lanesSeed draws the order shuffled lanes start in. It is fixed, so a scale run that fails fails again.
const lanesSeed = 17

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
	if name == wakeCommandName {
		flags.StringVar(&options.wake, "wake", "", "the wake as JSON, read from standard input when empty")
		flags.DurationVar(&options.timeLeft, "time-left", 0, "how long this invocation has left, none when zero")
		takes = "--wakes, --allow-remote, --wake and --time-left"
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
				"--secrets, --page-size, --lanes, %s",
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
	flags.StringVar(&options.lanes, "lanes", slice.LanesPolicy,
		"policy, in-order or shuffled: how each loops run their lanes")
}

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
	if _, err := slice.LanesNamed(options.lanes, lanesSeed); err != nil {
		return fmt.Errorf("guard serve: %w", err)
	}
	if options.wakes != wakesInside && options.wakes != wakesEventBridge {
		return fmt.Errorf("guard serve: --wakes is inside or eventbridge, found %q", options.wakes)
	}
	return checkAddr(options)
}

func runServe(ctx context.Context, args []string) error {
	options, err := parseServe(args)
	if err != nil {
		return err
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
	// rearm tells serve's arming goroutine that the routes were reloaded, under --wakes eventbridge.
	rearm chan struct{}
}

// wire builds the guard: the store, the hub, the worker client, the engine and the API over them.
func wire(ctx context.Context, s serving) (*engine.Engine, *server.Server, error) {
	withSecrets(&s)
	table := loadConnections(s)
	p, err := enginePartsOf(s, table)
	if err != nil {
		return nil, nil, err
	}
	client := worker.New(s.options.worker)
	checkWorker(ctx, client, s)
	hub, tools := events.NewHub(), loadTools(s)
	memoryStore, live, book := storeOf(s), connectorOf(ctx, s, table, tools), bookOf(s)
	cards, people := channelsOf(s, table, memoryStore), approvers.File{Path: s.options.approvers}
	folders := finishedErasures(ctx, s, runFolderOf(s, memoryStore, book), memoryStore)
	e := engine.New(engine.Options{
		Store: memoryStore, Workers: engine.NewWorkers(s.options.worker, client), Hub: hub, Mode: s.options.mode,
		Clock: s.clock, Logger: s.logger, Connections: table, Tools: tools, Connector: live, Wakes: s.wakes,
		Models: p.live, Spend: p.spend, Channels: cards, Memory: p.memory, Knowledge: p.knowledge, Approvers: people,
		Controls: p.controls, InvocationEnd: invocationEnd(s), Checkpoints: book,
		RunFolders: folders, Lanes: lanesOf(s.options), PageSize: s.options.pageSize,
		Slices: s.slices,
	})
	plans := server.NewPlans(os.DirFS(s.options.plans), e.Check)
	p.controls.Effect(e.Effects())
	routes := loadEntries(s)
	if err := errors.Join(reloaded(plans), refuseOpenRemote(s, routes)); err != nil {
		e.Close()
		return nil, nil, err
	}
	front, signedIn := frontOf(s, memoryStore, hintFetcher(live, tools))
	api := server.New(server.Options{
		Entries: routes, Clock: s.clock, Env: s.env, Door: front, Console: signedIn, Approvers: people,
		Engine: e, Store: memoryStore, Hub: hub, Plans: plans, Logger: s.logger, AllowRemote: s.options.allowRemote,
		View: viewOf(s.options.view), Mode: s.options.mode, Samples: samplesOf(s.options.samples), ModelsLive: p.live != nil,
		NewWorker: func(address string) engine.Worker { return worker.New(address) },
		Answers:   cards.Desk(e, people), WaitCap: s.options.waitCap, Subjects: subjectsOf(s, memoryStore, p, folders, book),
		SignIns: signInRoutes(s, table), Controls: p.controls, Notes: folders,
		Syncs: withRuns(syncsOf(s, plans, p, sourcesOf(s, table, tools)), memoryStore, book, e),
		Reach: reachOf(s, table, tools),
	})
	watchRoutes(s, routes)
	return e, api, nil
}

func reloaded(plans *server.Plans) error {
	if err := plans.Reload(); err != nil {
		return fmt.Errorf("guard serve: %w", err)
	}
	return nil
}

func doorOf(s serving, held store.Store, fetch door.Fetcher) *door.Door {
	live, public, limiter := s.options.mode == engine.ModeLive, consoleOf(s.options), door.NewStoredLimiter(held)
	return &door.Door{Keys: keys.NewStore(s.options.keys), Limiter: limiter, Live: live, Public: public, Fetch: fetch}
}

// loadConnections reads the compiled connections, or holds none and says so: a live tool step then reaches nothing.
func loadConnections(s serving) *connections.Table {
	table, err := connections.Load(s.options.connections)
	if err != nil && s.options.mode == engine.ModeLive {
		s.logger.Warn("no connection reaches any host, as the connections file cannot be read: run baori build",
			slog.Any("error", err))
		return nil
	}
	return table
}

// loadTools reads the compiled connector tools, or holds none and says so: a live connector tool then never runs.
func loadTools(s serving) *connections.Tools {
	table, err := connections.LoadTools(s.options.tools)
	if err != nil && s.options.mode == engine.ModeLive {
		s.logger.Warn("no connector tool runs, as the tools file cannot be read: run baori build",
			slog.Any("error", err))
		return nil
	}
	return table
}

// loadEntries routes from the entries file, or routes nothing and says so in one sentence.
func loadEntries(s serving) *entries.Source {
	routes := entries.NewSource(s.options.entries)
	table, err := routes.Read()
	if err != nil {
		s.logger.Warn("nothing is routed, as the entries file cannot be read: run baori build", slog.Any("error", err))
		return routes
	}
	setEntries(routes, table, s)
	return routes
}

func checkWorker(ctx context.Context, client *worker.Client, s serving) {
	bounded, cancel := context.WithTimeout(ctx, healthTimeout)
	defer cancel()
	if err := client.Health(bounded); err != nil {
		s.logger.Warn("the worker does not answer, steps will fail until it does",
			slog.String("worker", s.options.worker), slog.Any("error", err))
	}
}

// start checks where wakes are armed, opens the store, then wires the guard over it. serve and guard wake refuse
// --wakes eventbridge off the Postgres store before it.
func start(ctx context.Context, s *serving) (kept, *engine.Engine, *server.Server, error) {
	withSecrets(s)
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
	e, api, err := wire(ctx, *s)
	if err != nil {
		_ = opened.Close()
		return kept{}, nil, nil, err
	}
	return opened, e, api, nil
}

// serve refuses --wakes eventbridge off the Postgres store, then serves.
func serve(ctx context.Context, listener net.Listener, s serving) error {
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
	opened, e, api, err := start(ctx, &s)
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
	if err := startTimers(watching, &owner, s, e, api); err != nil {
		_ = listener.Close()
		return err
	}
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

// lanesOf is the lanes setting guard serve was given, checked by checkServe.
func lanesOf(options serveOptions) slice.Lanes {
	lanes, _ := slice.LanesNamed(options.lanes, lanesSeed)
	return lanes
}
