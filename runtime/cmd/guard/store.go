package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/guard/scale"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/runlock"
	"github.com/baori-ai/baori/runtime/internal/engine/slowtool"
	knowledgewire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	memoryrules "github.com/baori-ai/baori/runtime/internal/memory"
	memorywire "github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/runfolder"
	"github.com/baori-ai/baori/runtime/internal/runfolder/retention"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/signin"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/checkpoints"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/store/postgres"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/looptable"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/spendtable"
	"github.com/baori-ai/baori/runtime/internal/telemetry"
	"github.com/baori-ai/baori/runtime/internal/tickets"
)

// noDurableStore is the one warning of a guard on --store memory.
const noDurableStore = "this guard has no durable store, so its repeat keys and rate limits are neither shared with " +
	"another guard nor kept across a restart; its month spend stays in the locked spend file"

// storeMemory is the --store value that keeps everything in this process, for tests and fakes runs.
const storeMemory = "memory"

// kept is the store the guard runs on: the store, the memory records and knowledge drivers beside it when it is
// durable, and how the log and doctor name it.
type kept struct {
	store.Store
	records   memorywire.Driver
	knowledge knowledgewire.Driver
	kind      string
	name      string
	signIns   *signin.Service
	months    monthSpend
	desk      frontdesk.Desk
	cards     *frontdesk.Cards
	loops     checkpoints.Book
	// sealer seals what the store keeps of a run, its input and its working files; nil keeps them in clear.
	sealer runfolder.Sealer
}

// monthSpend is a durable store that keeps the month spend in its own tables.
type monthSpend interface {
	MonthSpend(ctx context.Context, now time.Time) (*spendtable.Table, error)
}

// storeConfig is the compiled config/store.ts: the Postgres connection the store lives on.
type storeConfig struct {
	Store      int    `json:"store"`
	Connection string `json:"connection"`
}

// errNoStore refuses an empty --store, so a guard never falls back to keeping nothing without being told to.
var errNoStore = errors.New(
	"guard serve: --store is empty; name the store file, or memory for a guard that keeps nothing")

// openStore opens the store the options choose: memory with --store memory, the Postgres connection config/store.ts
// names when it was built, and the embedded file otherwise. An empty --store is refused.
func openStore(ctx context.Context, s serving, table *connections.Table) (kept, error) {
	if s.options.store == "" {
		return kept{}, errNoStore
	}
	if s.options.store == storeMemory {
		return kept{Store: memory.New(), kind: storeMemory, name: storeMemory}, nil
	}
	config, found, err := readStoreConfig(s.options.storeConfig)
	if err != nil {
		return kept{}, err
	}
	if found {
		return openPostgres(ctx, s, table, config.Connection)
	}
	if err := checkIgnored(s.options.store); err != nil {
		return kept{}, err
	}
	opened, err := embedded.Open(ctx, s.options.store)
	if err != nil {
		return kept{}, fmt.Errorf("guard serve: %w", err)
	}
	return keptOf(s, opened, embedded.Name, opened.Path())
}

func readStoreConfig(path string) (storeConfig, bool, error) {
	var config storeConfig
	data, err := os.ReadFile(filepath.Clean(path))
	if errors.Is(err, os.ErrNotExist) {
		return config, false, nil
	}
	if err != nil {
		return config, false, fmt.Errorf("guard serve: reading %s: %w", path, err)
	}
	if err := json.Unmarshal(data, &config); err != nil || config.Store != 1 || config.Connection == "" {
		return config, false, fmt.Errorf("guard serve: %s is not a store config this guard reads; run baori build", path)
	}
	return config, true, nil
}

func openPostgres(ctx context.Context, s serving, table *connections.Table, name string) (kept, error) {
	address, err := postgresURL(s, table, name)
	if err != nil {
		return kept{}, err
	}
	if _, err := memoryKeyOf(s); s.options.mode == engine.ModeLive && err != nil {
		return kept{}, fmt.Errorf("guard serve: the store connection %s is Postgres, and %s cannot be read (%w); set "+
			"it to the same 32 random bytes as 64 hex digits on every host, since each host would otherwise seal the "+
			"stored run inputs under its own key file and no other host could open them", name, memoryrules.KeyEnv, err)
	}
	pool, err := postgres.PoolFrom(s.env)
	if err != nil {
		return kept{}, fmt.Errorf("guard serve: %w", err)
	}
	opened, err := postgres.Open(ctx, name, address, pool)
	if err != nil {
		return kept{}, fmt.Errorf("guard serve: %w", err)
	}
	return keptOf(s, opened, postgres.Name, name)
}

// durable is a store the guard keeps on disk or on Postgres: its runs, memory, knowledge and month spend.
type durable interface {
	store.Store
	sealable
	monthSpend
	Memory(name string) *sqlstore.Memory
	Knowledge(name string) *sqlstore.Knowledge
}

// keptOf seals the run inputs a durable store keeps and gives it as the guard keeps it, closing it when it cannot.
func keptOf(s serving, opened durable, kind, name string) (kept, error) {
	sealer, err := sealInputs(s, opened)
	if err != nil {
		_ = opened.Close()
		return kept{}, err
	}
	return kept{
		Store: opened, records: opened.Memory(kind), knowledge: opened.Knowledge(kind),
		kind: kind, name: name, months: opened, sealer: sealer,
	}, nil
}

// postgresURL reads the url of the store's connection from the environment key its config names.
func postgresURL(s serving, table *connections.Table, name string) (string, error) {
	connection, known := connectionOf(table, name)
	if !known || connection.Driver != postgres.Name {
		return "", fmt.Errorf("guard serve: config/store.ts names %s, which is not a postgres connection in "+
			"config/connections.ts; run baori build", name)
	}
	at := slices.IndexFunc(connection.Env, func(k connections.EnvKey) bool { return k.Setting == "url" })
	if at < 0 || s.env(connection.Env[at].Key) == "" {
		return "", fmt.Errorf("guard serve: the store connection %s reads its url from the environment, and it is not set",
			name)
	}
	return s.env(connection.Env[at].Key), nil
}

func connectionOf(table *connections.Table, name string) (connections.Connection, bool) {
	if table == nil {
		return connections.Connection{}, false
	}
	connection, known := table.Connections[name]
	return connection, known
}

// checkIgnored refuses a store file in a project whose folder the project's .gitignore does not list, so the file is
// never committed. The project is the folder above the store's folder, when it holds a .gitignore or a package.json.
func checkIgnored(path string) error {
	folder := filepath.Dir(filepath.Clean(path))
	root, name := filepath.Dir(folder), filepath.Base(folder)
	data, err := os.ReadFile(filepath.Clean(filepath.Join(root, ".gitignore")))
	if err != nil && !isFile(filepath.Join(root, "package.json")) {
		return nil
	}
	allowed := []string{name, name + "/", "/" + name, "/" + name + "/", name + "/*", "/" + name + "/*"}
	for line := range strings.SplitSeq(string(data), "\n") {
		if slices.Contains(allowed, strings.TrimSpace(line)) {
			return nil
		}
	}
	return fmt.Errorf("guard serve: %s/ is not in .gitignore, so the store file %s could be committed; "+
		"add the line %s/ to .gitignore, or run baori build, which adds it", name, path, name)
}

func isFile(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// ticketMinter mints slow tool tickets on the customer's front door, never the guard's own listen address.
type ticketMinter struct {
	keys func() [][]byte
	base string
}

func (m ticketMinter) Mint(ref tickets.Ref) string {
	return tickets.Mint(m.keys()[0], m.base, ref)
}

// ticketKeys are the ticket keys derived from the run input root, which a durable store keeps beside it, so every
// guard process on the store opens the tickets another minted: the current one, then the one of the previous memory
// key, read through the secrets reader on each use, so a ticket issued before a rotation verifies after it. A guard
// keeping its runs in memory mints for itself alone.
func ticketKeys(s serving) (func() [][]byte, error) {
	if s.kept == nil || s.kept.kind == storeMemory {
		key, err := hex.DecodeString(freshSecret())
		return func() [][]byte { return [][]byte{key} }, err
	}
	rotation, err := inputRotation(s, func(k memoryrules.Keys) []byte { return k.Ticket })
	if err != nil {
		return nil, fmt.Errorf("guard serve: the ticket key: %w", err)
	}
	var mu sync.Mutex
	last, _, _ := rotation()
	return func() [][]byte {
		current, previous, err := rotation()
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			return [][]byte{last}
		}
		last = current
		return slices.DeleteFunc([][]byte{current, previous}, func(key []byte) bool { return key == nil })
	}, nil
}

// startSlowTools gives the engine its ticket minter and this process's run leases, serves the ticket answers, then
// resumes every run left running whose lease lapsed and gives every waiting run its kept ticket answers again. Guard
// start, serve and wake all reach it, so a run whose guard process died is resumed from its record, not interrupted.
func startSlowTools(s serving, e *engine.Engine, api *server.Server) error {
	keys, err := ticketKeys(s)
	if err != nil {
		return err
	}
	var leases *runlock.Leases
	if s.kept != nil && s.kept.kind != storeMemory {
		leases = &runlock.Leases{Store: s.kept.Store, Holder: "guard_" + freshSecret()[:16], Clock: s.clock}
	}
	var minter slowtool.Minter = ticketMinter{keys: keys, base: consoleOf(s.options)}
	if s.minted != nil {
		minter = scale.MintTold{Minter: minter, Told: s.minted}
	}
	e.UseSlowTools(minter, leases)
	checked := tickets.Checked{Host: controlledHost{e, e.Effects()}, Desk: deskIn(s), Now: s.clock.Now}
	api.MountTickets(tickets.HandlerUnder(checked, keys, s.clock.Now, s.logger))
	if e.Callbacks().Models != nil {
		api.MountCallbacks(modelWebhooks(s, e))
	}
	if err := e.ResumeLapsed(); err != nil {
		return fmt.Errorf("guard serve: resuming the runs found running: %w", err)
	}
	return nil
}

// startStore opens the store before the guard accepts any request, migrating it first, and says in the log which store
// it runs on. A run found running is resumed once the engine is wired, by startSlowTools.
func startStore(ctx context.Context, s *serving) (kept, error) {
	withSecrets(s)
	if s.logger == nil {
		s.logger = slog.New(slog.DiscardHandler)
	}
	table := loadConnections(*s)
	opened, err := openStore(ctx, *s, table)
	if err != nil {
		return kept{}, err
	}
	fillRuns(ctx, s.logger, opened.Store)
	opened.desk = deskOf(*s, opened.Store)
	opened.loops = loopsOf(opened.Store)
	if s.checkpointed != nil {
		opened.loops = s.checkpointed(opened.loops)
	}
	opened.Store = exporting(*s, table, opened.Store, connections.Fence{})
	opened.cards = &frontdesk.Cards{Desk: opened.desk, Now: nowOf(*s), Logger: s.logger}
	s.kept = &opened
	s.logger.Info("the guard keeps its runs in a store", slog.String("store", opened.kind), slog.String("at", opened.name))
	if opened.kind == storeMemory {
		s.logger.Warn(noDurableStore)
	}
	return opened, nil
}

// driverOTLP is the built-in driver of the one trace collector a project may declare.
const driverOTLP = "otlp"

// exporting wraps the store so each run that ends is exported as a trace, when the connections declare an otlp
// connection; with none the store is returned as it is, and no socket is opened. The collector's headers are read from
// the guard's environment once, and every send crosses the connection's fence to its one declared host and port.
func exporting(s serving, table *connections.Table, held store.Store, fence connections.Fence) store.Store {
	if table == nil {
		return held
	}
	for _, name := range slices.Sorted(maps.Keys(table.Connections)) {
		connection := table.Connections[name]
		address, _ := connection.Settings[urlSetting].(string)
		parsed, err := url.Parse(address)
		if connection.Driver != driverOTLP || err != nil || parsed.Host == "" {
			continue
		}
		headers := map[string]string{}
		for _, read := range connection.Env {
			if header, ok := strings.CutPrefix(read.Setting, "headers."); ok {
				headers[header] = s.env(read.Key)
			}
		}
		network := table.Exact(name, fence, 1<<16, connections.ServerOf(parsed, true))
		s.logger.Info("the guard exports each run's trace", slog.String("connection", name))
		return telemetry.Wrap(held, telemetry.Collector{
			Connection: name, URL: address, Headers: headers, Network: network,
		}, s.logger)
	}
	return held
}

// fillBatch is how many runs stored before version 6 one fill transaction reads.
const fillBatch = 200

// fillRuns fills, in the background and batch by batch, the search columns of runs stored before version 6. It
// resumes after a restart, since a filled run is marked, and holds no lock longer than one run's write.
func fillRuns(ctx context.Context, logger *slog.Logger, held store.Store) {
	filler, ok := held.(interface {
		FillRuns(ctx context.Context, batch int) (int, error)
	})
	if !ok {
		return
	}
	fill := func() bool {
		filled, err := filler.FillRuns(ctx, fillBatch)
		if err != nil {
			logger.Warn("the run search fill stopped, and starts again with the guard", slog.String("error", err.Error()))
		}
		return err == nil && filled > 0
	}
	if !fill() {
		return
	}
	go func() {
		more := true
		for more && ctx.Err() == nil {
			more = fill()
		}
	}()
}

// controlledHost is the engine as the tickets door sees it: it takes answers and says what the control in force does
// to them.
type controlledHost struct {
	tickets.Host
	tickets.Controlled
}

// storeOf gives the store serve opened, each run write copied onto its status card on the front desk, or one in
// memory when none was, as tests that wire the guard do.
// loopsOf opens the checkpoint book with the store: its loop tables on the embedded file and Postgres, and a book in
// this process on --store memory.
func loopsOf(held store.Store) checkpoints.Book {
	if tables, ok := held.(interface{ Checkpoints() *looptable.Table }); ok {
		return tables.Checkpoints()
	}
	return checkpoints.NewInside()
}

// runFoldersOf is where the guard keeps run folders: the --run-folders directory, else runs/ beside the embedded store
// file, and in this process on --store memory.
func runFoldersOf(s serving) runfolder.Folder {
	switch {
	case s.options.runFolders != "":
		return runfolder.Local{Root: s.options.runFolders}
	case s.options.store == storeMemory || s.options.store == "":
		return runfolder.NewInside()
	}
	return runfolder.Local{Root: filepath.Join(filepath.Dir(s.options.store), "runs")}
}

// runFolderOf keeps each run's folder from the run database: its working files sealed under the run input key when the
// store seals, every secret the secrets reader read withheld from every file, and an erasure that waited for a run to
// end forgetting the run's loop checkpoints in book.
func runFolderOf(s serving, runs runfolder.Runs, book checkpoints.Book) runfolder.Indexer {
	x := runfolder.Indexer{Folder: runFoldersOf(s), Runs: runs, Loops: book}
	if erasing, ok := runs.(interface{ EraseContent(runID string) error }); ok {
		x.EraseRun = erasing.EraseContent
	}
	if s.kept != nil && s.kept.sealer != nil {
		x.Sealer = s.kept.sealer
	}
	if s.secrets != nil {
		x.Secrets = s.secrets.Values
	}
	return x
}

// finishedErasures finishes, as the guard starts, every erasure that waited for a run that has since ended, so one
// whose last status change was missed, by a crash or a failed write, is not lost. One that cannot be finished is
// logged and stays waiting for the next start or daily sweep. It gives the folders back.
func finishedErasures(
	ctx context.Context, s serving, folders runfolder.Indexer, runs retention.Runs,
) runfolder.Indexer {
	_, err := retention.Sweep{Runs: runs, Pending: folders.FinishPending}.FinishPending(ctx)
	if err != nil && s.logger != nil {
		s.logger.Warn("an erasure waiting for an ended run could not be finished", slog.String("error", err.Error()))
	}
	return folders
}

// bookOf is the checkpoint book of the store the guard keeps, or one in this process before a store is kept.
func bookOf(s serving) checkpoints.Book {
	if s.kept == nil || s.kept.loops == nil {
		return checkpoints.NewInside()
	}
	return s.kept.loops
}

func storeOf(s serving) store.Store {
	if s.kept == nil {
		return memory.New()
	}
	return s.kept.cards.Wrap(s.kept.Store)
}
