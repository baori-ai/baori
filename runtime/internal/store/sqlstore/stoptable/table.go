// Package stoptable keeps the one row an emergency stop on AWS needs besides its flag: the cap on running copies that
// was there before it, and whether the cap was lowered. Only a guard on Lambda makes the table, outside the numbered
// versions of the store and at its first use, so no other install holds it.
package stoptable

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/controls/capacity"
)

// ErrUnreachable marks a note the database could not read or write.
var ErrUnreachable = errors.New("the emergency stop's capacity note could not be reached")

const create = `CREATE TABLE IF NOT EXISTS stop_capacity (id BIGINT PRIMARY KEY, known BIGINT NOT NULL,
	earlier BIGINT NOT NULL, state TEXT NOT NULL, lanes BIGINT NOT NULL)`

// Table is the note over one database.
type Table struct {
	db *sql.DB
	q  func(string) string

	mu   sync.Mutex
	made bool
}

// New gives the note over a database. q rewrites the ? placeholders for the engine.
func New(db *sql.DB, q func(string) string) *Table {
	return &Table{db: db, q: q}
}

// ensure makes the table when it is missing, once for each process.
func (t *Table) ensure(ctx context.Context) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.made {
		return nil
	}
	if _, err := t.db.ExecContext(ctx, create); err != nil {
		return fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	t.made = true
	return nil
}

func (t *Table) run(ctx context.Context, statement string, args ...any) error {
	if err := t.ensure(ctx); err != nil {
		return err
	}
	if _, err := t.db.ExecContext(ctx, t.q(statement), args...); err != nil {
		return fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	return nil
}

func flag(known bool) int {
	if known {
		return 1
	}
	return 0
}

// Load gives the note, and whether there is one.
func (t *Table) Load(ctx context.Context) (capacity.Note, bool, error) {
	var note capacity.Note
	var known int
	if err := t.ensure(ctx); err != nil {
		return note, false, err
	}
	err := t.db.QueryRowContext(ctx, `SELECT known, earlier, state, lanes FROM stop_capacity WHERE id = 1`).
		Scan(&known, &note.Earlier, &note.State, &note.Lanes)
	if errors.Is(err, sql.ErrNoRows) {
		return capacity.Note{}, false, nil
	}
	if err != nil {
		return capacity.Note{}, false, fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	note.Known = known == 1
	return note, true, nil
}

// Keep writes the note of a stop, over an older one.
func (t *Table) Keep(ctx context.Context, note capacity.Note) error {
	return t.run(ctx, `INSERT INTO stop_capacity (id, known, earlier, state, lanes) VALUES (1, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET known = excluded.known, earlier = excluded.earlier, state = excluded.state,
		lanes = excluded.lanes`, flag(note.Known), note.Earlier, note.State, note.Lanes)
}

// Mark changes the state and the cap now of the note there is; with none it changes nothing, so a note cleared
// meanwhile stays gone.
func (t *Table) Mark(ctx context.Context, state string, lanes int) error {
	return t.run(ctx, `UPDATE stop_capacity SET state = ?, lanes = ? WHERE id = 1`, state, lanes)
}

// Clear takes the note away once its stop is released.
func (t *Table) Clear(ctx context.Context) error {
	return t.run(ctx, `DELETE FROM stop_capacity WHERE id = 1`)
}
