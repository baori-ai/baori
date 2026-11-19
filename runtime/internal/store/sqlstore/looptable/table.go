// Package looptable is the checkpoint book of one SQL store: loop_checkpoints holds where each loop of a run got to,
// and loop_items its item results so far, both written in one transaction per batch.
package looptable

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/store/checkpoints"
)

// ErrHoldsProgress marks a step down refused because a running run holds a checkpoint, the only copy of its progress.
var ErrHoldsProgress = errors.New("a running run holds a checkpoint")

// Steps is version 12 of every SQL store: the loop checkpoints and their item results, keyed by run first, so every
// read and the forgetting of a run go by the run.
func Steps(integer string) []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS loop_checkpoints (run_id TEXT NOT NULL, loop TEXT NOT NULL, bookmark TEXT NOT NULL,
			carried TEXT NOT NULL, done ` + integer + ` NOT NULL, status TEXT NOT NULL, PRIMARY KEY (run_id, loop))`,
		`CREATE TABLE IF NOT EXISTS loop_items (run_id TEXT NOT NULL, loop TEXT NOT NULL, item_key TEXT NOT NULL,
			ord ` + integer + ` NOT NULL, doc TEXT NOT NULL, PRIMARY KEY (run_id, loop, item_key))`,
		`CREATE INDEX IF NOT EXISTS loop_items_order ON loop_items (run_id, loop, ord)`,
	}
}

// Down takes version 12 away again: the two loop tables.
func Down() []string {
	return []string{`DROP TABLE IF EXISTS loop_items`, `DROP TABLE IF EXISTS loop_checkpoints`}
}

// RefuseDown refuses the step down while a running run holds a checkpoint: dropping it would lose the only copy of
// how far the loop got.
func RefuseDown(ctx context.Context, tx *sql.Tx, name string) error {
	var held int
	err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM loop_checkpoints c JOIN runs r ON r.id = c.run_id
		WHERE r.status = 'running'`).Scan(&held)
	if err != nil {
		return fmt.Errorf("reading the loop checkpoints of %s: %w", name, err)
	}
	if held > 0 {
		return fmt.Errorf("%w: the store %s holds %d checkpoints of running runs, and stepping it down would lose "+
			"their progress, so it is refused; let the runs finish first", ErrHoldsProgress, name, held)
	}
	return nil
}

// Dialect is what the store the tables live in gives them.
type Dialect struct {
	DB *sql.DB
	// Tx runs one transaction; a durable one is on disk before it returns.
	Tx func(ctx context.Context, durable bool, fn func(*sql.Tx) error) error
	// Q rewrites the ? placeholders for the engine.
	Q func(query string) string
}

// Table is the checkpoint book over one database.
type Table struct {
	d Dialect
}

// New gives the book over the database the dialect names.
func New(d Dialect) *Table {
	return &Table{d: d}
}

var _ checkpoints.Book = (*Table)(nil)

func unreachable(what string, err error) error {
	return fmt.Errorf("%w: %s: %w", checkpoints.ErrUnreachable, what, err)
}

// Save writes the checkpoint and the batch in one durable transaction; a key the loop holds keeps its place.
func (t *Table) Save(ctx context.Context, cp checkpoints.Checkpoint, items []checkpoints.Item) error {
	return t.d.Tx(ctx, true, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, t.d.Q(`INSERT INTO loop_checkpoints (run_id, loop, bookmark, carried, done, status)
			VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT (run_id, loop) DO UPDATE SET bookmark = excluded.bookmark,
			carried = excluded.carried, done = excluded.done, status = excluded.status`),
			cp.Run, cp.Loop, cp.Bookmark, string(cp.Carried), cp.Count, cp.Status)
		if err != nil {
			return unreachable("writing a checkpoint", err)
		}
		var next int64
		err = tx.QueryRowContext(ctx, t.d.Q(`SELECT COALESCE(MAX(ord), 0) FROM loop_items WHERE run_id = ? AND loop = ?`),
			cp.Run, cp.Loop).Scan(&next)
		if err != nil {
			return unreachable("reading the item order", err)
		}
		for _, item := range items {
			next++
			_, err := tx.ExecContext(ctx, t.d.Q(`INSERT INTO loop_items (run_id, loop, item_key, ord, doc)
				VALUES (?, ?, ?, ?, ?) ON CONFLICT (run_id, loop, item_key) DO UPDATE SET doc = excluded.doc`),
				cp.Run, cp.Loop, item.Key, next, string(item.Doc))
			if err != nil {
				return unreachable("writing an item result", err)
			}
		}
		return nil
	})
}

// Checkpoint reads a loop's last checkpoint.
func (t *Table) Checkpoint(ctx context.Context, run, loop string) (checkpoints.Checkpoint, bool, error) {
	cp := checkpoints.Checkpoint{Run: run, Loop: loop}
	var carried string
	err := t.d.DB.QueryRowContext(ctx, t.d.Q(`SELECT bookmark, carried, done, status FROM loop_checkpoints
		WHERE run_id = ? AND loop = ?`), run, loop).Scan(&cp.Bookmark, &carried, &cp.Count, &cp.Status)
	if errors.Is(err, sql.ErrNoRows) {
		return checkpoints.Checkpoint{}, false, nil
	}
	if err != nil {
		return checkpoints.Checkpoint{}, false, unreachable("reading a checkpoint", err)
	}
	if carried != "" {
		cp.Carried = []byte(carried)
	}
	return cp, true, nil
}

// Items reads a loop's item results in the order they were first saved.
func (t *Table) Items(ctx context.Context, run, loop string) ([]checkpoints.Item, error) {
	rows, err := t.d.DB.QueryContext(ctx, t.d.Q(`SELECT item_key, doc FROM loop_items WHERE run_id = ? AND loop = ?
		ORDER BY ord`), run, loop)
	if err != nil {
		return nil, unreachable("reading item results", err)
	}
	defer func() { _ = rows.Close() }()
	found := []checkpoints.Item{}
	for rows.Next() && err == nil {
		var key, doc string
		err = rows.Scan(&key, &doc)
		found = append(found, checkpoints.Item{Key: key, Doc: []byte(doc)})
	}
	if err = errors.Join(err, rows.Err()); err != nil {
		return nil, unreachable("reading an item result", err)
	}
	return found, nil
}

// Forget removes every checkpoint and item result of a run in one transaction.
func (t *Table) Forget(ctx context.Context, run string) error {
	return t.d.Tx(ctx, true, func(tx *sql.Tx) error {
		for _, statement := range []string{
			`DELETE FROM loop_items WHERE run_id = ?`,
			`DELETE FROM loop_checkpoints WHERE run_id = ?`,
		} {
			if _, err := tx.ExecContext(ctx, t.d.Q(statement), run); err != nil {
				return unreachable("forgetting a run's loops", err)
			}
		}
		return nil
	})
}
