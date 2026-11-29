// Package heldtable keeps the held wakes of one SQL store: one table held_wakes keyed by the wake's name, with an
// index on the due time. An upsert and a cancel go by the name; a claim deletes one bounded batch of due rows, oldest
// first, through the due-time index in one statement that hands the deleted rows back, so two ticks never claim one
// wake, and arms a repeating wake's next time in the same transaction. Only a cloud install that fires held wakes
// creates the table, so the AWS and server installs never hold it.
package heldtable

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ErrUnreachable marks a held wake the database could not read or write. Nothing of it was changed.
var ErrUnreachable = errors.New("the held wakes table could not be reached")

// Row is one held wake: its name, its kind, when it is due, its step key and its repeating cadence as JSON (empty
// for none), and how many times firing it failed.
type Row struct {
	Name    string
	Kind    string
	Due     time.Time
	Step    string
	Cadence string
	Tries   int
}

// Steps creates the held wakes table and its due-time index, each only when missing, so applying them again
// changes nothing and no other table is touched.
func Steps(integer string) []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS held_wakes (name TEXT NOT NULL PRIMARY KEY, kind TEXT NOT NULL,
			due_at ` + integer + ` NOT NULL, step TEXT NOT NULL DEFAULT '', cadence TEXT NOT NULL DEFAULT '',
			tries ` + integer + ` NOT NULL DEFAULT 0)`,
		`CREATE INDEX IF NOT EXISTS held_wakes_due ON held_wakes (due_at)`,
	}
}

// Down takes the held wakes table and its index away again, and nothing else.
func Down() []string {
	return []string{`DROP INDEX IF EXISTS held_wakes_due`, `DROP TABLE IF EXISTS held_wakes`}
}

// Dialect is what the store the table lives in gives it: sqlstore's TableParts and the engine's words.
type Dialect struct {
	DB *sql.DB
	// Tx runs one transaction; a durable one is on disk before it returns.
	Tx func(ctx context.Context, durable bool, fn func(*sql.Tx) error) error
	// Q rewrites the ? placeholders for the engine.
	Q func(query string) string
	// Integer is the engine's 64-bit integer type.
	Integer string
	// SkipLocked follows the due-time read of a claim: rows another claim holds are passed over, not waited on.
	// Empty where a writer already holds the whole file.
	SkipLocked string
}

// Embedded is the dialect of the embedded SQLite store.
func Embedded(db *sql.DB, tx func(context.Context, bool, func(*sql.Tx) error) error, q func(string) string) Dialect {
	return Dialect{DB: db, Tx: tx, Q: q, Integer: "INTEGER"}
}

// Postgres is the dialect of the Postgres store.
func Postgres(db *sql.DB, tx func(context.Context, bool, func(*sql.Tx) error) error, q func(string) string) Dialect {
	return Dialect{DB: db, Tx: tx, Q: q, Integer: "BIGINT", SkipLocked: " FOR UPDATE SKIP LOCKED"}
}

// Table is the held wakes over one database.
type Table struct {
	d Dialect
}

// New gives the held wakes over the database the dialect names.
func New(d Dialect) *Table {
	return &Table{d: d}
}

func unreachable(what string, err error) error {
	return fmt.Errorf("%w: %s: %w", ErrUnreachable, what, err)
}

// Ensure creates the table and its index when they are missing, in one durable transaction.
func (t *Table) Ensure(ctx context.Context) error {
	return t.run(ctx, "creating the held wakes table", Steps(t.d.Integer))
}

// Drop takes the table and its index away, and nothing else.
func (t *Table) Drop(ctx context.Context) error {
	return t.run(ctx, "dropping the held wakes table", Down())
}

func (t *Table) run(ctx context.Context, what string, statements []string) error {
	err := t.d.Tx(ctx, true, func(tx *sql.Tx) error {
		for _, statement := range statements {
			if _, err := tx.ExecContext(ctx, statement); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return unreachable(what, err)
	}
	return nil
}

const columns = `name, kind, due_at, step, cadence, tries`

const insert = `INSERT INTO held_wakes (` + columns + `) VALUES (?, ?, ?, ?, ?, ?)`

func values(row Row) []any {
	return []any{row.Name, row.Kind, row.Due.UnixNano(), row.Step, row.Cadence, row.Tries}
}

// Upsert holds a wake under its name: a new name is added, a held one is replaced whole, its tries cleared.
func (t *Table) Upsert(ctx context.Context, row Row) error {
	row.Tries = 0
	_, err := t.d.DB.ExecContext(ctx, t.d.Q(insert+` ON CONFLICT (name) DO UPDATE SET kind = excluded.kind,
		due_at = excluded.due_at, step = excluded.step, cadence = excluded.cadence, tries = 0`), values(row)...)
	if err != nil {
		return unreachable("holding the wake "+row.Name, err)
	}
	return nil
}

// Restore holds a wake again only while its name is free, so a wake armed again since the claim keeps its new time.
func (t *Table) Restore(ctx context.Context, row Row) error {
	_, err := t.d.DB.ExecContext(ctx, t.d.Q(insert+` ON CONFLICT (name) DO NOTHING`), values(row)...)
	if err != nil {
		return unreachable("holding the wake "+row.Name+" again", err)
	}
	return nil
}

// Cancel deletes the wake held under a name; a name not held counts as cancelled.
func (t *Table) Cancel(ctx context.Context, name string) error {
	if _, err := t.d.DB.ExecContext(ctx, t.d.Q(`DELETE FROM held_wakes WHERE name = ?`), name); err != nil {
		return unreachable("cancelling the wake "+name, err)
	}
	return nil
}

// Claim deletes at most limit rows due at now, oldest first, through the due-time index, and gives them back. A row
// with a cadence is held again at the time next gives for it, in the same transaction; a zero time holds nothing. A
// row another claim deleted first is not given back, so each due wake is claimed once.
func (t *Table) Claim(ctx context.Context, now time.Time, limit int, next func(Row) time.Time) ([]Row, error) {
	var claimed []Row
	err := t.d.Tx(ctx, true, func(tx *sql.Tx) error {
		rows, err := t.take(ctx, tx, now, limit)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if err := t.again(ctx, tx, row, next); err != nil {
				return err
			}
		}
		claimed = rows
		return nil
	})
	if err != nil {
		return nil, unreachable("claiming the due wakes", err)
	}
	return claimed, nil
}

func (t *Table) take(ctx context.Context, tx *sql.Tx, now time.Time, limit int) ([]Row, error) {
	found, err := tx.QueryContext(ctx, t.d.Q(`DELETE FROM held_wakes WHERE name IN (SELECT name FROM held_wakes
		WHERE due_at <= ? ORDER BY due_at, name LIMIT ?`+t.d.SkipLocked+`) RETURNING `+columns),
		now.UnixNano(), limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = found.Close() }()
	rows := []Row{}
	for found.Next() {
		var row Row
		var due int64
		if err := found.Scan(&row.Name, &row.Kind, &due, &row.Step, &row.Cadence, &row.Tries); err != nil {
			return nil, err
		}
		row.Due = time.Unix(0, due).UTC()
		rows = append(rows, row)
	}
	return rows, found.Err()
}

func (t *Table) again(ctx context.Context, tx *sql.Tx, row Row, next func(Row) time.Time) error {
	if row.Cadence == "" {
		return nil
	}
	at := next(row)
	if at.IsZero() {
		return nil
	}
	row.Due, row.Tries = at, 0
	_, err := tx.ExecContext(ctx, t.d.Q(insert+` ON CONFLICT (name) DO NOTHING`), values(row)...)
	return err
}
