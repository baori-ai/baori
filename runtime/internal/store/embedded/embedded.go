// Package embedded is the default store outside tests: one local SQLite file, written by a pure-Go engine so the guard
// stays one static binary. The file and every side file are owner-only, a second guard on the same file is refused,
// the schema is created on first start and migrated forward after a backup, and erased content is vacuumed out.
package embedded

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/consoletable"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/gatetables"
	"github.com/baori-ai/baori/runtime/internal/store/tokens"
)

// DefaultPath is where the store lives in a project.
const DefaultPath = "storage/baori.db"

const (
	fileMode   = 0o600
	folderMode = 0o700
)

// Name is the driver name the embedded store's memory records declare.
const Name = "embedded"

// Store is the embedded store: the shared SQL store over the file, holding the file's lock.
type Store struct {
	*sqlstore.Store
	*tokens.SQL
	*consoletable.Table
	gatetables.Tables
	db   *sql.DB
	path string
	lock *os.File
}

// HeldError says another guard holds the store file.
type HeldError struct {
	Path string
}

// Error gives the sentence.
func (e *HeldError) Error() string {
	return fmt.Sprintf("the store %s is held by another guard on this machine; stop that guard, then start this one",
		e.Path)
}

// ErrUnreadable marks a store file that is not a database this guard can read, such as a corrupt or torn one.
var ErrUnreadable = errors.New("the store file cannot be read")

// Open opens the store file, creating it and its owner-only folder on first start, and brings its schema to this
// guard's version. It never starts empty in place of a file it cannot read.
func Open(ctx context.Context, path string) (*Store, error) {
	return openWith(ctx, sqliteDriver, path, steps())
}

func openWith(ctx context.Context, driver, path string, schema [][]string) (*Store, error) {
	if err := prepare(path); err != nil {
		return nil, err
	}
	held, err := lock(path)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open(driver, dsn(path))
	if err != nil {
		_ = held.Close()
		return nil, fmt.Errorf("opening the store %s: %w", path, err)
	}
	db.SetMaxOpenConns(1)
	opened, err := sqlstore.New(ctx, db, path, dialect(path, db, schema))
	if err != nil {
		_ = db.Close()
		_ = held.Close()
		return nil, unreadable(path, err)
	}
	return &Store{
		Store: opened, SQL: tokens.New(db, false),
		Table:  consoletable.New(consoletable.Dialect{DB: db, Q: func(q string) string { return q }}),
		Tables: gatetables.New(db, func(q string) string { return q }, "INTEGER"),
		db:     db, path: path, lock: held,
	}, nil
}

// Path is the store file.
func (s *Store) Path() string {
	return s.path
}

// Close flushes the file, folds the write-ahead log back into it and releases the lock.
func (s *Store) Close() error {
	err := s.Store.Close()
	return errors.Join(err, s.lock.Close())
}

func prepare(path string) error {
	folder := filepath.Dir(path)
	if err := os.MkdirAll(folder, folderMode); err != nil {
		return fmt.Errorf("creating the store folder %s: %w", folder, err)
	}
	if err := os.Chmod(folder, folderMode); err != nil {
		return fmt.Errorf("making the store folder %s owner-only: %w", folder, err)
	}
	file, err := os.OpenFile(filepath.Clean(path), os.O_CREATE|os.O_RDWR, fileMode)
	if err != nil {
		return fmt.Errorf("creating the store %s: %w", path, err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("creating the store %s: %w", path, err)
	}
	return os.Chmod(path, fileMode)
}

// dsn opens the file with a write-ahead log, deleted content overwritten, temporary tables in memory, foreign keys
// kept and a commit that reaches the disk only when a durable write asks for it. Every transaction begins IMMEDIATE,
// taking the write lock at BEGIN rather than failing on a lock upgrade, and waits on the busy timeout for it
// (RL-00da): the two always go together.
func dsn(path string) string {
	return "file:" + path + "?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=secure_delete(ON)" +
		"&_pragma=temp_store(MEMORY)" + busyTimeout + "&_pragma=foreign_keys(ON)&_txlock=immediate"
}

// busyTimeout is how long, 5 seconds, any connection to a store file waits for a lock another one holds before it
// gives up with SQLITE_BUSY.
const busyTimeout = "&_pragma=busy_timeout(5000)"

func dialect(path string, db *sql.DB, schema [][]string) sqlstore.Dialect {
	return sqlstore.Dialect{
		Steps: schema, Sync: `PRAGMA synchronous = FULL`, Unsync: `PRAGMA synchronous = NORMAL`,
		Compact: compact, Words: words(), Field: Field,
		BeforeMigrate: func(ctx context.Context, found int) error { return backup(ctx, db, path, found) },
	}
}

// Field is the expression that reads one field of a document as SQLite does.
func Field(name string) string {
	return `CASE WHEN json_valid(doc) THEN COALESCE(json_extract(doc, '$.` + name + `'), '') ELSE '' END`
}

// compact checkpoints the write-ahead log into the file, vacuums the freed pages away and empties the log again, so
// nothing erased stays in a free page or in the log.
func compact(ctx context.Context, db *sql.DB) error {
	for _, statement := range []string{`PRAGMA wal_checkpoint(TRUNCATE)`, `VACUUM`, `PRAGMA wal_checkpoint(TRUNCATE)`} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("running %s: %w", statement, err)
		}
	}
	return nil
}

// BackupPath is the copy taken before the store at a version is migrated forward.
func BackupPath(path string, version int) string {
	return fmt.Sprintf("%s.v%d.bak", path, version)
}

func backup(ctx context.Context, db *sql.DB, path string, found int) error {
	target := BackupPath(path, found)
	if err := os.Remove(target); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("replacing the backup %s: %w", target, err)
	}
	if _, err := db.ExecContext(ctx, `VACUUM INTO ?`, target); err != nil {
		return fmt.Errorf("backing up the store %s before migrating it: %w", path, err)
	}
	return os.Chmod(target, fileMode)
}

// unreadable turns an engine error on open into one sentence that names the file and the way out.
func unreadable(path string, err error) error {
	if !looksCorrupt(err) {
		return err
	}
	return fmt.Errorf("%w: %s is not a store this guard can read (%w); it was left as it is, so nothing in it is lost: "+
		"restore a backup beside it, or move it away to start with an empty store", ErrUnreadable, path, err)
}
