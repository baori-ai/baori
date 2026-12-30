package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/guard/compiled"
	"github.com/baori-ai/baori/runtime/cmd/guard/keyedwire"
	"github.com/baori-ai/baori/runtime/cmd/guard/scale"
	"github.com/baori-ai/baori/runtime/cmd/guard/storewire"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/runlock"
	"github.com/baori-ai/baori/runtime/internal/engine/slice"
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
	"github.com/baori-ai/baori/runtime/internal/store/dataapi"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/store/postgres"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/spendtable"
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
	// room says how many connections the store's pool has free; nil for a store with no pool of its own.
	room func() slice.Room
	// tenant is the environment's tenant: every run the guard creates and every front desk key it writes carry it.
	tenant string
	// schema is the schema version the store is on, zero for one that keeps nothing.
	schema int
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
	if s.options.Store == "" {
		return kept{}, errNoStore
	}
	if s.options.Store == storeMemory {
		return kept{Store: memory.New(), kind: storeMemory, name: storeMemory}, nil
	}
	config, found, err := readStoreConfig(s.options.StoreConfig)
	if err != nil {
		return kept{}, err
	}
	if found {
		if connection, known := connectionOf(table, config.Connection); known && connection.Driver == dataapi.Name {
			return openDataAPI(ctx, s, table, config.Connection)
		}
		return openPostgres(ctx, s, table, config.Connection)
	}
	if keyedwire.HeldTarget(envOf(s)) {
		return openCloud(ctx, s)
	}
	if err := storewire.CheckIgnored(s.options.Store); err != nil {
		return kept{}, err
	}
	opened, err := embedded.Open(ctx, s.options.Store)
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
	return openPostgresWith(s, name, func(pool postgres.Pool) (*postgres.Store, error) {
		return postgres.Open(ctx, name, address, pool)
	})
}

// durable is a store the guard keeps on disk or on Postgres: its runs, memory, knowledge and month spend.
type durable interface {
	store.Store
	sealable
	monthSpend
	Current() int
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
		room: roomIn(opened), schema: opened.Current(),
	}, nil
}

// roomIn asks a store with a connection pool how much of it is free. The embedded file and the Data API have no pool
// to ask, so they give nil and a loop's lanes never move for them.
func roomIn(opened any) func() slice.Room {
	pool, ok := opened.(interface{ Room() (int, bool) })
	if !ok {
		return nil
	}
	return func() slice.Room {
		free, pooled := pool.Room()
		return slice.Room{Pooled: pooled, Free: free}
	}
}

// roomOf is the room of the store serve opened, or nil when none was.
func roomOf(s serving) func() slice.Room {
	if s.kept == nil {
		return nil
	}
	return s.kept.room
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
		leases = &runlock.Leases{Store: s.kept.Store, Holder: holderOf(s), Clock: s.clock}
	}
	var minter slowtool.Minter = ticketMinter{keys: keys, base: consoleOf(s.options)}
	if s.minted != nil {
		minter = scale.MintTold{Minter: minter, Told: s.minted}
	}
	e.UseSlowTools(minter, leases)
	checked := tickets.Checked{
		Host: controlledHost{e, e.Effects()}, Desk: deskIn(s), Tenant: tenantIn(s), Now: s.clock.Now,
	}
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
	table := compiled.Connections(s.options.Connections, s.options.Mode == engine.ModeLive, s.logger)
	opened, err := openStore(ctx, *s, table)
	if err != nil {
		return kept{}, err
	}
	tenant, err := storewire.TenantOf(envOf(*s))
	if err != nil {
		_ = opened.Close()
		return kept{}, err
	}
	storewire.FillRuns(ctx, s.logger, opened.Store)
	opened.desk = deskOf(*s, opened.Store)
	opened.loops = storewire.LoopsOf(opened.Store)
	if s.checkpointed != nil {
		opened.loops = s.checkpointed(opened.loops)
	}
	opened.Store = storewire.Exporting(s.env, s.logger, table, opened.Store, connections.Fence{})
	opened.tenant = tenant
	opened.cards = &frontdesk.Cards{Desk: opened.desk, Tenant: tenant, Now: nowOf(*s), Logger: s.logger}
	s.kept = &opened
	s.logger.Info("the guard keeps its runs in a store", slog.String("store", opened.kind), slog.String("at", opened.name))
	if opened.kind == storeMemory {
		s.logger.Warn(noDurableStore)
	}
	return opened, nil
}

// controlledHost is the engine as the tickets door sees it: it takes answers and says what the control in force does
// to them.
type controlledHost struct {
	tickets.Host
	tickets.Controlled
}

// runFoldersOf is where the guard keeps run folders: the --run-folders directory, else runs/ beside the embedded store
// file, and in this process on --store memory.
func runFoldersOf(s serving) runfolder.Folder {
	switch {
	case s.options.RunFolders != "":
		return runfolder.Local{Root: s.options.RunFolders}
	case s.options.Store == storeMemory || s.options.Store == "":
		return runfolder.NewInside()
	}
	return runfolder.Local{Root: filepath.Join(filepath.Dir(s.options.Store), "runs")}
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

// storeOf gives the store serve opened, each run write copied onto its status card on the front desk, or one in
// memory when none was, as tests that wire the guard do.
func storeOf(s serving) store.Store {
	if s.kept == nil {
		return memory.New()
	}
	origin := storewire.OriginOf(envOf(s), s.kept.schema)
	return s.kept.cards.Wrap(storewire.Originated(storewire.Tenanted(s.kept.Store, s.kept.tenant), origin))
}
