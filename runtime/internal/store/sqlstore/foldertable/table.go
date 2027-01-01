// Package foldertable keeps the one number a location gate sets for an environment: how many days a run folder is kept
// after its run is resolved. Only a guard on Lambda makes the table, outside the numbered versions of the store and at
// its first use, so no other install holds it.
package foldertable

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// ErrUnreachable marks a number the database could not read or write.
var ErrUnreachable = errors.New("how long run folders are kept could not be reached")

const create = `CREATE TABLE IF NOT EXISTS run_folder_days (id BIGINT PRIMARY KEY, days BIGINT NOT NULL)`

const set = `INSERT INTO run_folder_days (id, days) VALUES (1, ?) ON CONFLICT (id) DO UPDATE SET days = excluded.days`

// Table is the number over one database.
type Table struct {
	db *sql.DB
	q  func(string) string
}

// New gives the number over a database. q rewrites the ? placeholders for the engine.
func New(db *sql.DB, q func(string) string) *Table { return &Table{db: db, q: q} }

func (t *Table) run(ctx context.Context, statement string, days int) error {
	_, err := t.db.ExecContext(ctx, create)
	if err == nil {
		_, err = t.db.ExecContext(ctx, t.q(statement), days)
	}
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	return nil
}

// Load gives the days set, or 0 when nobody set any.
func (t *Table) Load(ctx context.Context) (int, error) {
	days := 0
	_, err := t.db.ExecContext(ctx, create)
	if err == nil {
		err = t.db.QueryRowContext(ctx, `SELECT days FROM run_folder_days WHERE id = 1`).Scan(&days)
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	return days, nil
}

// Set sets the days, over any other number.
func (t *Table) Set(ctx context.Context, days int) error { return t.run(ctx, set, days) }

// Raise sets the days in one statement, unless more are set already.
func (t *Table) Raise(ctx context.Context, days int) error {
	return t.run(ctx, set+` WHERE run_folder_days.days < excluded.days`, days)
}
