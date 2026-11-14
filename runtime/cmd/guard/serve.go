package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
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
}

func parseServe(args []string) (serveOptions, error) {
	var options serveOptions
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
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
	flags.StringVar(&options.spend, "spend", ".baori/spend.jsonl", "the month spend record, kept with --models-live")
	flags.StringVar(&options.approvers, "approvers", ".baori/approvers.json", "who may answer from a channel")
	flags.StringVar(&options.console, "console", "", "the console address a card's run page link opens")
	flags.StringVar(&options.store, "store", embedded.DefaultPath, "the store file, or memory to keep nothing")
	flags.StringVar(&options.storeConfig, "store-config", ".baori/store.json", "the compiled store choice")
	flags.BoolVar(&options.allowRemote, "allow-remote", false, "allow listening on a non-loopback address")
	if err := flags.Parse(args); err != nil {
		return options, fmt.Errorf(
			"guard serve: %w, it takes --addr, --plans, --entries, --keys, --connections, --tools, --worker, --mode, --view, "+
				"--samples, --models, --models-live, --spend, --approvers, --console, --store, --store-config and --allow-remote",
			err)
	}
	if flags.NArg() > 0 {
		return options, fmt.Errorf("guard serve takes no arguments, found %q", flags.Arg(0))
	}
	if options.mode != engine.ModeFakes && options.mode != engine.ModeLive {
		return options, fmt.Errorf("guard serve: --mode is fakes or live, found %q", options.mode)
	}
	if err := checkAddr(options); err != nil {
		return options, err
	}
	return options, nil
}

func checkAddr(options serveOptions) error {
	if options.allowRemote || isLoopback(options.addr) {
		return nil
	}
	return fmt.Errorf(
		"guard serve: %s is not a loopback address, use 127.0.0.1 or pass --allow-remote to listen beyond this machine",
		options.addr)
}

func isLoopback(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.Unmap().IsLoopback()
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
	return serve(ctx, listener, serving{options: options, logger: logger})
}

// serving is what serve needs besides its context and listener.
type serving struct {
	options serveOptions
	logger  *slog.Logger
	// clock is the time the engine, the door and the scheduler read. Nil is the system clock.
	clock scheduler.Clock
	// env reads the guard's environment for a model key. Nil is the process environment.
	env func(string) string
	// kept is the store serve opened. Nil keeps everything in memory, as tests that wire the guard do.
	kept *kept
}

// wire builds the guard: the store, the hub, the worker client, the engine and the API over them.
func wire(ctx context.Context, s serving) (*engine.Engine, *server.Server, error) {
	table := loadConnections(s)
	if s.env == nil {
		s.env = osEnv
	}
	p, err := enginePartsOf(s, table)
	if err != nil {
		return nil, nil, err
	}
	client := worker.New(s.options.worker)
	checkWorker(ctx, client, s)
	memoryStore := storeOf(s)
	hub, tools := events.NewHub(), loadTools(s)
	cards, people := channelsOf(s, table, memoryStore), approvers.File{Path: s.options.approvers}
	e := engine.New(engine.Options{
		Store: memoryStore, Workers: engine.NewWorkers(s.options.worker, client), Hub: hub, Mode: s.options.mode,
		Clock: s.clock, Logger: s.logger, Connections: table, Tools: tools, Connector: connectorOf(ctx, s, table, tools),
		Models: p.live, Spend: p.spend, Channels: cards, Memory: p.memory, Knowledge: p.knowledge, Approvers: people,
	})
	plans := server.NewPlans(os.DirFS(s.options.plans), e.Check)
	if err := plans.Reload(); err != nil {
		e.Close()
		return nil, nil, fmt.Errorf("guard serve: %w", err)
	}
	routes := entries.NewSource(s.options.entries)
	loadEntries(routes, s)
	if err := refuseOpenRemote(s, routes); err != nil {
		e.Close()
		return nil, nil, err
	}
	api := server.New(server.Options{
		Entries: routes, Clock: s.clock, Env: s.env,
		Door:   doorOf(s, memoryStore),
		Engine: e, Store: memoryStore, Hub: hub, Plans: plans, Logger: s.logger, AllowRemote: s.options.allowRemote,
		View: viewOf(s.options.view), Mode: s.options.mode, Samples: samplesOf(s.options.samples), ModelsLive: p.live != nil,
		NewWorker: func(address string) engine.Worker { return worker.New(address) },
		Answers:   cards.Desk(e, people),
		Subjects:  subjectsOf(s, memoryStore, p),
		Syncs:     syncsOf(s, plans, p, sourcesOf(s, table, tools)), Reach: reachOf(s, table, tools),
	})
	return e, api, nil
}

func storeOf(s serving) store.Store {
	if s.kept == nil {
		return memory.New()
	}
	return s.kept.Store
}

func doorOf(s serving, held store.Store) *door.Door {
	live := s.options.mode == engine.ModeLive
	return &door.Door{Keys: keys.NewStore(s.options.keys), Limiter: door.NewStoredLimiter(held), Live: live}
}

// refuseOpenRemote refuses --allow-remote while an open route is held, since a proxy makes outside callers look local.
func refuseOpenRemote(s serving, routes *entries.Source) error {
	if s.options.allowRemote && routes.Table().Open() {
		return errors.New("guard serve: --allow-remote is refused while entries.json holds an open route, " +
			"since a proxy on this machine makes outside callers look local; remove .public() and build again")
	}
	return nil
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

// connectorOf builds, for a live guard, what calls the connector tools: the mcp tools, each connection held against
// its pins at start, and the API description and package tools the executor expresses. The key is read here, from the
// guard's environment, only when a call is made, never by the worker. On fakes nothing is built or reached.
func connectorOf(ctx context.Context, s serving, table *connections.Table, tools *connections.Tools) engine.Connector {
	if s.options.mode != engine.ModeLive {
		return nil
	}
	source := connector.Source{Table: table, Env: s.env, Logger: s.logger}
	return &connector.Live{
		MCP: connector.Pinned(ctx, source, tools), HTTP: &connector.Executor{Source: source, Tools: tools},
	}
}

// reachOf lists, for a live guard, the connector tools the executor expresses and their hosts, from the same answer
// guard tools gives. On fakes a run reaches nothing.
func reachOf(s serving, table *connections.Table, tools *connections.Tools) []server.Reach {
	if s.options.mode != engine.ModeLive || tools == nil {
		return nil
	}
	reach := []server.Reach{}
	for _, line := range connector.Callable(table, tools) {
		if line.Live {
			reach = append(reach, server.Reach{Tool: line.Tool, Hosts: line.Hosts})
		}
	}
	return reach
}

// loadEntries routes from the entries file, or routes nothing and says so in one sentence.
func loadEntries(routes *entries.Source, s serving) {
	table, err := routes.Read()
	if err != nil {
		s.logger.Warn("nothing is routed, as the entries file cannot be read: run baori build", slog.Any("error", err))
		return
	}
	routes.Set(table)
}

// viewOf gives the bundle folder, or no view at all with no flag: GET / then says how to build it.
func viewOf(folder string) fs.FS {
	if folder == "" {
		return nil
	}
	return server.ViewFolder(folder)
}

func samplesOf(folder string) fs.FS {
	if folder == "" {
		return nil
	}
	return os.DirFS(folder)
}

func checkWorker(ctx context.Context, client *worker.Client, s serving) {
	bounded, cancel := context.WithTimeout(ctx, healthTimeout)
	defer cancel()
	if err := client.Health(bounded); err != nil {
		s.logger.Warn("the worker does not answer, steps will fail until it does",
			slog.String("worker", s.options.worker), slog.Any("error", err))
	}
}

// start opens the store, then wires the guard over it.
func start(ctx context.Context, s *serving) (kept, *engine.Engine, *server.Server, error) {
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

// serve answers until the context ends, then shuts down gracefully: requests finish, streams end, runs stop.
func serve(ctx context.Context, listener net.Listener, s serving) error {
	if s.clock == nil {
		s.clock = guardClock()
	}
	opened, e, api, err := start(ctx, &s)
	if err != nil {
		_ = listener.Close()
		return err
	}
	defer func() { _ = opened.Close() }()
	defer e.Close()
	web := &http.Server{
		Handler:           withTestRoutes(s.clock, api.Handler()),
		ReadHeaderTimeout: headerTimeout,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	var owner sync.WaitGroup
	serveErr := make(chan error, 1)
	owner.Go(func() { serveErr <- web.Serve(listener) })
	defer owner.Wait()
	watching, stopWatching := context.WithCancel(ctx)
	defer stopWatching()
	owner.Go(func() { e.WatchExpiry(watching) })
	owner.Go(func() { scheduler.New(s.clock, api.Scheduled()).Run(watching) })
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
