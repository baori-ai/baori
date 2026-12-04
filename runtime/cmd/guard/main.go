package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/guard/compiled"
	"github.com/baori-ai/baori/runtime/cmd/guard/mcpcmd"
	"github.com/baori-ai/baori/runtime/cmd/guard/phasehwire"
	"github.com/baori-ai/baori/runtime/cmd/guard/phasehwire/homes"
	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/controls/command"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/slice"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/registration"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/postgres"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
)

const version = "0.1.0"

// controlsTimeout bounds one call `guard controls` makes to a guard.
const controlsTimeout = 30 * time.Second

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("baori guard %s: name a command, `guard serve`, `guard wake`, `guard store`, `guard tools`, "+
			"`guard webhooks`, `guard mcp`, `guard controls`, `guard scale` or `guard version`", version)
	}
	switch args[0] {
	case serveCommandName, wakeCommandName, "mcp":
		return runUntilStopped(args[0], args[1:])
	case "version":
		fmt.Println("baori guard " + version)
		return nil
	case scaleCommandName:
		return runScale(context.Background(), args[1:], os.Stdout, slog.New(slog.NewTextHandler(os.Stderr, nil)))
	case "store":
		return runStore(context.Background(), args[1:], os.Stdout, osEnv)
	case "tools":
		return runTools(args[1:], os.Stdout)
	case "webhooks":
		return registration.Run(context.Background(), args[1:], os.Stdout, osEnv, connections.Fence{})
	case "controls":
		return command.Run(context.Background(), args[1:], command.Streams{
			In: os.Stdin, Out: os.Stdout, Env: osEnv, Client: &http.Client{Timeout: controlsTimeout},
		})
	default:
		return fmt.Errorf("baori guard %s: %q is not a command, "+
			"use `guard serve`, `guard wake`, `guard store`, `guard tools`, `guard webhooks`, `guard mcp`, `guard controls`, "+
			"`guard scale` or `guard version`",
			version, args[0])
	}
}

// runUntilStopped runs a long-lived command, serve, wake or mcp, until an interrupt or SIGTERM stops it.
func runUntilStopped(name string, args []string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	switch name {
	case serveCommandName:
		parent, rest, err := takeParentPID(args)
		if err != nil {
			return err
		}
		watched, release := watchParent(ctx, parent, os.Stdin, os.Getppid, parentWatchEvery)
		defer release()
		return runServe(watched, rest)
	case wakeCommandName:
		return runWake(ctx, args, os.Stdin, slog.New(slog.NewTextHandler(os.Stderr, nil)))
	default:
		return mcpcmd.Run(ctx, args, os.Stdin, os.Stdout, os.Stderr, secretsEnv())
	}
}

// parentWatchEvery is how often a guard started with --parent-pid looks at who its parent is.
const parentWatchEvery = time.Second

// takeParentPID reads out --parent-pid <pid>, which only baori dev passes: the pid of the process that started the
// guard. It gives zero when the flag is absent, so a production guard watches nothing.
func takeParentPID(args []string) (int, []string, error) {
	var rest []string
	parent := 0
	for i := 0; i < len(args); i++ {
		name, value, joined := strings.Cut(strings.TrimLeft(args[i], "-"), "=")
		if !strings.HasPrefix(args[i], "-") || name != "parent-pid" {
			rest = append(rest, args[i])
			continue
		}
		if !joined && i+1 < len(args) {
			i++
			value = args[i]
		}
		pid, err := strconv.Atoi(value)
		if err != nil || pid <= 0 {
			return 0, nil, fmt.Errorf("guard serve: --parent-pid takes the process number of the program that started the "+
				"guard, found %q", value)
		}
		parent = pid
	}
	return parent, rest, nil
}

// watchParent gives a context that ends when the given one does, when in reaches its end, or when the guard's parent
// is no longer the process it was started by. Zero is no watch: ctx is given back and a closed standard input
// changes nothing.
func watchParent(ctx context.Context, parent int, in io.Reader, ppid func() int, every time.Duration,
) (context.Context, context.CancelFunc) {
	if parent == 0 {
		return ctx, func() {}
	}
	watched, cancel := context.WithCancel(ctx)
	go func() {
		_, _ = io.Copy(io.Discard, in)
		cancel()
	}()
	go func() {
		tick := time.NewTicker(every)
		defer tick.Stop()
		for {
			select {
			case <-watched.Done():
				return
			case <-tick.C:
				if ppid() != parent {
					cancel()
					return
				}
			}
		}
	}()
	return watched, cancel
}

// storeLine is the one JSON line `guard store` prints for doctor, so TypeScript never reads the store itself.
type storeLine struct {
	Kind string `json:"kind"`
	At   string `json:"at"`
	embedded.Health
	Memory    driverLine `json:"memory"`
	Knowledge driverLine `json:"knowledge"`
}

// driverLine is the memory or knowledge driver a store gives, as doctor shows it: whether it keeps what it holds across
// a restart, whether it searches by meaning, and why not.
type driverLine struct {
	Driver     string `json:"driver"`
	Durable    bool   `json:"durable"`
	Meaning    bool   `json:"meaning"`
	MeaningOff string `json:"meaningOff,omitempty"`
}

// noKeeping is why a guard on --store memory keeps nothing and searches by words only.
const noKeeping = "the guard keeps nothing across a restart on --store memory, and searches by words only"

// unreached is why search by meaning is off when the Postgres store did not answer.
const unreached = "the store did not answer, so search by meaning is off until it does"

// runStore prints the store the guard would run on: its kind, file path or connection name, schema version and health.
func runStore(ctx context.Context, args []string, out io.Writer, env func(string) string) error {
	if len(args) > 0 && args[0] == "sign-in" {
		return runSignIns(ctx, args[1:], out, env)
	}
	var options serveOptions
	flags := flag.NewFlagSet("store", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&options.store, "store", embedded.DefaultPath, "the store file, or memory")
	flags.StringVar(&options.storeConfig, "store-config", ".baori/store.json", "the compiled store choice")
	flags.StringVar(&options.connections, "connections", ".baori/connections.json", "the compiled connections")
	if err := flags.Parse(args); err != nil {
		return fmt.Errorf("guard store: %w, it takes --store, --store-config and --connections", err)
	}
	line, err := storeLineOf(ctx, options, env)
	if err != nil {
		return err
	}
	data, err := json.Marshal(line)
	if err != nil {
		return fmt.Errorf("guard store: %w", err)
	}
	_, err = fmt.Fprintln(out, string(data))
	return err
}

func storeLineOf(ctx context.Context, options serveOptions, env func(string) string) (storeLine, error) {
	if options.store == storeMemory {
		return storeLine{
			Kind: storeMemory, At: storeMemory,
			Health:    embedded.Health{OK: true, Reason: "nothing is kept across a restart"},
			Memory:    driverLine{Driver: storeMemory},
			Knowledge: driverLine{Driver: storeMemory, MeaningOff: noKeeping},
		}, nil
	}
	config, found, err := readStoreConfig(options.storeConfig)
	if err != nil {
		return storeLine{}, err
	}
	if !found {
		return storeLine{
			Kind: embedded.Name, At: options.store, Health: embedded.Inspect(ctx, options.store),
			Memory:    driverLine{Driver: embedded.Name, Durable: true},
			Knowledge: driverLine{Driver: embedded.Name, Durable: true, MeaningOff: sqlstore.WordsOnly},
		}, nil
	}
	line := storeLine{Kind: postgres.Name, At: config.Connection}
	table, _ := connections.Load(options.connections)
	s := serving{options: options, env: env}
	address, err := postgresURL(s, table, config.Connection)
	looked := postgres.Looked{MeaningOff: unreached}
	if err == nil {
		looked, err = postgres.Look(ctx, config.Connection, address)
	}
	line.Version, line.Current = looked.Version, looked.Current
	line.OK = err == nil
	line.Reason = reasonOf(err)
	if err != nil {
		looked.MeaningOff = unreached
	}
	line.Memory = driverLine{Driver: postgres.Name, Durable: true}
	line.Knowledge = driverLine{
		Driver: postgres.Name, Durable: true, Meaning: looked.MeaningOff == "", MeaningOff: looked.MeaningOff,
	}
	return line, nil
}

func reasonOf(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// runTools prints, as one JSON line for doctor and dev --live, whether a live guard calls each API description and
// package tool, so TypeScript never works it out itself.
func runTools(args []string, out io.Writer) error {
	var options serveOptions
	flags := flag.NewFlagSet("tools", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&options.connections, "connections", ".baori/connections.json", "the compiled connections")
	flags.StringVar(&options.tools, "tools", ".baori/tools.json", "the compiled connector tools")
	if err := flags.Parse(args); err != nil {
		return fmt.Errorf("guard tools: %w, it takes --connections and --tools", err)
	}
	table, err := connections.Load(options.connections)
	if err != nil {
		return fmt.Errorf("guard tools: %w", err)
	}
	tools, err := connections.LoadTools(options.tools)
	if err != nil {
		return fmt.Errorf("guard tools: %w", err)
	}
	data, err := json.Marshal(map[string]any{"tools": connector.Callable(table, tools)})
	if err != nil {
		return fmt.Errorf("guard tools: %w", err)
	}
	_, err = fmt.Fprintln(out, string(data))
	return err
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

// lanesOf is the lanes setting guard serve was given, checked by checkServe.
func lanesOf(options serveOptions) slice.Lanes {
	lanes, _ := compiled.Lanes(options.lanes)
	return lanes
}

// phaseOf wires phase H over a durable store: the hooks layer, the inbox answers, the built-in baori tools and their
// routes (phasehwire). A guard that keeps nothing durable runs without it.
func phaseOf(
	s serving, held store.Store, p engineParts, table *connections.Table, tools *connections.Tools, live engine.Connector,
) (*phasehwire.Wired, error) {
	tables := phasehwire.TablesOf(keptStoreOf(s))
	if tables == nil {
		return nil, nil
	}
	learned, brained, err := phasehwire.ReadSettings(filepath.Dir(s.options.connections))
	usage, usageErr := homes.Read(filepath.Dir(s.options.connections))
	in := phasehwire.Inputs{
		Tables: tables, Store: held, Memory: p.memory, Knowledge: p.knowledge, Tools: tools,
		People: approvers.File{Path: s.options.approvers}, Learning: learned, Brain: brained,
		Usage: usage, Driver: homes.DriversOf(table), Tenant: tenantIn(s), Clock: s.clockNow(), IDs: freshSecret,
		Env: s.env, Dev: s.options.dev,
	}
	if live != nil {
		in.Live = live
	}
	if p.memory != nil {
		in.MemoryRoot, in.Sealer = p.memory.Key, p.memory.Sealer
	}
	wired, wireErr := phasehwire.Wire(in)
	return wired, errors.Join(err, usageErr, wireErr)
}

// liveOf is the engine's tool caller: the phase H router in front of the live connector, none on fakes.
func liveOf(live engine.Connector, router phasehwire.Router) engine.Connector {
	if live == nil {
		return nil
	}
	return router
}

// partsOf reads the guard's secrets, its connections table and the parts the engine is built from.
func partsOf(ctx context.Context, s *serving) (*connections.Table, engineParts, error) {
	withSecrets(s)
	table := compiled.Connections(s.options.connections, s.options.mode == engine.ModeLive, s.logger)
	p, err := enginePartsOf(*s, table)
	if err != nil {
		return table, p, err
	}
	p.testEnv, err = testEnvOf(ctx, *s)
	return table, p, err
}

// overPhase puts the phase H store, tools and router in front of the guard's own, when phase H is wired.
func overPhase(
	phase *phasehwire.Wired, held store.Store, tools *connections.Tools, live engine.Connector,
) (store.Store, *connections.Tools, engine.Connector) {
	if phase == nil {
		return held, tools, live
	}
	return phase.Store, phase.Tools, liveOf(live, phase.Caller)
}
