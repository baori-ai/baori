// Package sqlstore is the store.Store both durable drivers share: one set of tables and queries over database/sql.
// The embedded driver runs it on a pure-Go SQLite file and the Postgres driver on pgx; each gives its dialect, its
// schema steps and what it does around a durable write.
package sqlstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/schema"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/desktable"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/looptable"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/runtenant"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/spendtable"
	"github.com/baori-ai/baori/runtime/internal/store/tokens"
)

// Dialect is what differs between the two engines.
type Dialect struct {
	// Steps lists the schema steps: step i takes the schema from version i to i+1, run in one transaction.
	Steps [][]string
	// Numbered says placeholders are $1, $2 rather than ?.
	Numbered bool
	// AddsColumnIfMissing says the engine runs ADD COLUMN IF NOT EXISTS itself; otherwise the store reads the
	// table's columns and skips a step statement whose column is there.
	AddsColumnIfMissing bool
	// ForUpdate locks the rows a read inside a transaction will change; empty where a writer already holds the file.
	ForUpdate string
	// LockWait bounds how long a month spend write waits for its row; empty where the engine has a busy timeout.
	LockWait string
	// Sync and Unsync run on the connection before and after a write that must be on disk before it is acknowledged.
	Sync, Unsync string
	// Compact runs after content is erased, so its bytes leave the file.
	Compact func(ctx context.Context, db *sql.DB) error
	// BeforeMigrate runs before the first forward step from the version found, such as taking a backup.
	BeforeMigrate func(ctx context.Context, found int) error
	// HexScopes keeps a repeat scope as hex, for an engine whose text refuses the NUL a scope holds.
	HexScopes bool
	// Field is the expression that takes one field out of a row's document inside the database, as JSON text, and empty
	// text when the document has no such field or cannot be read. With none, no field is read.
	Field func(name string) string
	// Words is how the knowledge driver searches passages by words.
	Words Words
	// Meaning is how it searches by meaning; nil searches by words only.
	Meaning *Meaning
}

// releaseField is the field of a run's document that names the release it started on.
const releaseField = "releaseDigest"

// Store is a store.Store over one database.
type Store struct {
	db         *sql.DB
	d          Dialect
	name       string
	vectors    *Vectors
	meaningOff string
	sealer     InputSealer
	fillHook   func(id string)
}

// ErrWrite marks a write the store could not make. Nothing of it was kept.
var ErrWrite = errors.New("the store could not save it")

// New brings the database's schema to this guard's version and gives the store over it. A schema ahead of this guard
// is refused with a sentence and left as it is.
func New(ctx context.Context, db *sql.DB, name string, d Dialect) (*Store, error) {
	if d.Field == nil {
		d.Field = func(string) string { return `''` }
	}
	s := &Store{db: db, d: d, name: name}
	if err := s.migrate(ctx); err != nil {
		return nil, err
	}
	s.enableMeaning(ctx)
	return s, nil
}

// MonthSpend gives the month spend kept in this store's tables, after pruning the months older than the last twelve.
func (s *Store) MonthSpend(ctx context.Context, now time.Time) (*spendtable.Table, error) {
	table := spendtable.New(spendtable.Dialect{
		DB: s.db, Tx: s.tx, Q: s.q, ForUpdate: s.d.ForUpdate,
		LockWait: s.d.LockWait,
	})
	return table, table.Prune(ctx, now)
}

// FrontDesk gives the front desk kept in this store's front_desk table, reading the time from now.
func (s *Store) FrontDesk(now func() time.Time) *desktable.Table {
	return desktable.New(desktable.Dialect{DB: s.db, Q: s.q, Hex: s.d.HexScopes, Now: now})
}

// Checkpoints gives the checkpoint book kept in this store's loop tables.
func (s *Store) Checkpoints() *looptable.Table {
	return looptable.New(looptable.Dialect{DB: s.db, Tx: s.tx, Q: s.q})
}

// Version reads the schema version the database records.
func (s *Store) Version(ctx context.Context) (int, error) {
	if _, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS baori_schema (version INTEGER NOT NULL)`); err != nil {
		return 0, fmt.Errorf("reading the schema version of %s: %w", s.name, err)
	}
	var found int
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM baori_schema`).Scan(&found)
	if err != nil {
		return 0, fmt.Errorf("reading the schema version of %s: %w", s.name, err)
	}
	return found, nil
}

// Current is the schema version this guard writes.
func (s *Store) Current() int {
	return len(s.d.Steps)
}

func (s *Store) migrate(ctx context.Context) error {
	found, err := s.Version(ctx)
	if err != nil {
		return err
	}
	action, err := schema.Decide(s.name, found, s.Current())
	if err != nil {
		return err
	}
	if action == schema.Migrate && s.d.BeforeMigrate != nil {
		if err := s.d.BeforeMigrate(ctx, found); err != nil {
			return err
		}
	}
	for version := found; version < s.Current(); version++ {
		if err := s.step(ctx, version); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) step(ctx context.Context, version int) error {
	return s.tx(ctx, true, func(tx *sql.Tx) error {
		for _, statement := range s.d.Steps[version] {
			statement, run, err := s.rerunnable(ctx, tx, statement)
			if err == nil && run {
				_, err = tx.ExecContext(ctx, statement)
			}
			if err != nil {
				return fmt.Errorf("migrating %s to schema version %d: %w", s.name, version+1, err)
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM baori_schema`); err != nil {
			return fmt.Errorf("migrating %s: %w", s.name, err)
		}
		_, err := tx.ExecContext(ctx, s.q(`INSERT INTO baori_schema (version) VALUES (?)`), version+1)
		return err
	})
}

// Close releases the database.
func (s *Store) Close() error {
	if err := s.db.Close(); err != nil {
		return fmt.Errorf("closing %s: %w", s.name, err)
	}
	return nil
}

// q rewrites ? placeholders as $1, $2 for a dialect that numbers them.
func (s *Store) q(query string) string {
	if !s.d.Numbered {
		return query
	}
	return tokens.Numbered(query)
}

// tx runs one transaction. A durable one is on disk before tx returns; the others are committed and reach the disk
// with the next durable one, which is the group commit of the durability policy.
func (s *Store) tx(ctx context.Context, durable bool, fn func(*sql.Tx) error) error {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrWrite, err)
	}
	defer func() { _ = conn.Close() }()
	if durable && s.d.Sync != "" {
		if _, err := conn.ExecContext(ctx, s.d.Sync); err != nil {
			return fmt.Errorf("%w: %w", ErrWrite, err)
		}
		defer func() { _, _ = conn.ExecContext(context.WithoutCancel(ctx), s.d.Unsync) }()
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrWrite, err)
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("%w: %w", ErrWrite, err)
	}
	return nil
}

func nanos(at time.Time) int64 {
	return at.UnixNano()
}

func timeOf(n int64) time.Time {
	return time.Unix(0, n).UTC()
}

func encode(value any) (string, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return "", fmt.Errorf("encoding a record: %w", err)
	}
	return string(data), nil
}

func decode(doc string, into any) error {
	if err := json.Unmarshal([]byte(doc), into); err != nil {
		return fmt.Errorf("reading a record: %w", err)
	}
	return nil
}

func notFound(kind, id string, err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%s %s: %w", kind, id, store.ErrNotFound)
	}
	return fmt.Errorf("reading %s %s: %w", kind, id, err)
}

// addIfMissing is the clause a step uses to add a column only when the table lacks it.
const addIfMissing = " ADD COLUMN IF NOT EXISTS "

// rerunnable gives the statement a step runs, so a step runs again over a schema that already holds it. Postgres
// adds a column only when it is missing by itself; SQLite has no such clause, so the store reads the table's columns
// and skips a statement whose column is there. Any other statement runs as written.
func (s *Store) rerunnable(ctx context.Context, tx *sql.Tx, statement string) (string, bool, error) {
	head, tail, found := strings.Cut(statement, addIfMissing)
	if !found || s.d.AddsColumnIfMissing {
		return statement, true, nil
	}
	table := strings.TrimSpace(strings.TrimPrefix(head, "ALTER TABLE"))
	column, _, _ := strings.Cut(strings.TrimSpace(tail), " ")
	columns, err := columnsOf(ctx, tx, table)
	if err != nil {
		return "", false, err
	}
	if slices.Contains(columns, column) {
		return "", false, nil
	}
	return head + " ADD COLUMN " + tail, true, nil
}

// columnsOf reads the names of a table's columns from a query that returns no rows.
func columnsOf(ctx context.Context, tx *sql.Tx, table string) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT * FROM `+table+` WHERE 1 = 0`) //nolint:gosec // a table a shipped step names
	if err != nil {
		return nil, fmt.Errorf("reading the columns of %s: %w", table, err)
	}
	defer func() { _ = rows.Close() }()
	columns, err := rows.Columns()
	if err != nil {
		return nil, fmt.Errorf("reading the columns of %s: %w", table, err)
	}
	return columns, nil
}

// keptCreation gives a run what its record was created with: its tenant, when it names none, and what it started on,
// so an update never moves a run to another tenant or release and its record and its row agree.
func (s *Store) keptCreation(tx *sql.Tx, run *store.Run) error {
	var doc string
	err := tx.QueryRowContext(s.ctx(), s.q(`SELECT doc FROM runs WHERE id = ?`), run.ID).Scan(&doc)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("run %s: %w", run.ID, store.ErrNotFound)
	}
	if err != nil {
		return fmt.Errorf("%w: reading the creation of run %s: %w", ErrWrite, run.ID, err)
	}
	var kept struct {
		Tenant string `json:"tenant"`
		store.Origin
	}
	_ = json.Unmarshal([]byte(doc), &kept)
	run.Origin = kept.Origin
	if run.Tenant == "" {
		run.Tenant = tenantOf(kept.Tenant)
	}
	return nil
}

func (s *Store) replaceRun(tx *sql.Tx, run store.Run, only string, args ...any) error {
	doc, err := s.encodeRun(run)
	if err != nil {
		return err
	}
	args = append([]any{run.Status, doc, string(run.Plan), run.ID}, args...)
	result, err := tx.ExecContext(s.ctx(), s.q(`UPDATE runs SET status = ?, doc = ?, plan = ? WHERE id = ?`+only), args...)
	return changed(result, err, "run", run.ID)
}

// tenantOf is the tenant a run is kept and read under: its own, or the default tenant when it names none, as a run
// kept before version 14 reads.
func tenantOf(tenant string) string {
	if tenant == "" {
		return runtenant.Default
	}
	return tenant
}
