// Package controltable keeps the control state of one SQL store and its record of controls: one row of state with a
// revision, changed only by an update that names the revision it read, and an append-only table of records written in
// the same transaction.
package controltable

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// ErrWrite marks a control the database did not take; nothing of it is in force.
var ErrWrite = errors.New("the control could not be written")

// ErrInForce marks a step down refused because a control is in force or a run is held or queued.
var ErrInForce = errors.New("the store holds a control or a held or queued run")

// Steps is version 10 of every SQL store: the control state and the record of controls. Serial is the key type that
// numbers each record as it is appended.
func Steps(integer, serial string) []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS control_state (id ` + integer + ` PRIMARY KEY, action TEXT NOT NULL,
			revision ` + integer + ` NOT NULL, who TEXT NOT NULL, at_ns ` + integer + ` NOT NULL, reason TEXT NOT NULL)`,
		`INSERT INTO control_state (id, action, revision, who, at_ns, reason) VALUES (1, 'none', 0, '', 0, '')
			ON CONFLICT (id) DO NOTHING`,
		`CREATE TABLE IF NOT EXISTS control_records (seq ` + serial + `, doc TEXT NOT NULL)`,
	}
}

// Down takes version 10 away again: the two control tables and nothing else.
func Down() []string {
	return []string{`DROP TABLE IF EXISTS control_records`, `DROP TABLE IF EXISTS control_state`}
}

// Dialect is what the store the tables live in gives them.
type Dialect struct {
	DB *sql.DB
	// Tx runs one transaction; a durable one is on disk before it returns.
	Tx func(ctx context.Context, durable bool, fn func(*sql.Tx) error) error
	// Q rewrites the ? placeholders for the engine.
	Q func(query string) string
}

// Table is the control state and its record over one database.
type Table struct {
	d Dialect
}

// New gives the controls over the database the dialect names.
func New(d Dialect) *Table {
	return &Table{d: d}
}

type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Control reads the state in force by its one key.
func (t *Table) Control(ctx context.Context) (store.ControlState, error) {
	return t.read(ctx, t.d.DB)
}

func (t *Table) read(ctx context.Context, on querier) (store.ControlState, error) {
	var held store.ControlState
	var at int64
	err := on.QueryRowContext(ctx, `SELECT action, revision, who, at_ns, reason FROM control_state WHERE id = 1`).
		Scan(&held.Action, &held.Revision, &held.Who, &at, &held.Reason)
	if err != nil {
		return store.ControlState{}, fmt.Errorf("%w: reading the control state: %w", ErrWrite, err)
	}
	if at != 0 {
		held.At = time.Unix(0, at).UTC()
	}
	return held, nil
}

// SetControl updates the state only from the revision before next, and appends the record, in one transaction.
func (t *Table) SetControl(ctx context.Context, next store.ControlState, record store.ControlRecord) (
	store.ControlState, error,
) {
	held := next
	err := t.d.Tx(ctx, true, func(tx *sql.Tx) error {
		done, err := tx.ExecContext(ctx, t.d.Q(`UPDATE control_state SET action = ?, revision = ?, who = ?, at_ns = ?,
			reason = ? WHERE id = 1 AND revision = ?`), next.Action, next.Revision, next.Who, nanos(next.At),
			next.Reason, next.Revision-1)
		if err != nil {
			return fmt.Errorf("%w: writing the control state: %w", ErrWrite, err)
		}
		if changed, err := done.RowsAffected(); err != nil || changed != 1 {
			held, err = t.read(ctx, tx)
			return errors.Join(fmt.Errorf("revision %d: %w", held.Revision, store.ErrStaleControl), err)
		}
		return t.append(ctx, tx, record)
	})
	return held, err
}

// RecordControl appends a record on its own.
func (t *Table) RecordControl(ctx context.Context, record store.ControlRecord) error {
	return t.d.Tx(ctx, true, func(tx *sql.Tx) error { return t.append(ctx, tx, record) })
}

func (t *Table) append(ctx context.Context, tx *sql.Tx, record store.ControlRecord) error {
	doc, err := json.Marshal(record)
	if err == nil {
		_, err = tx.ExecContext(ctx, t.d.Q(`INSERT INTO control_records (doc) VALUES (?)`), string(doc))
	}
	if err != nil {
		return fmt.Errorf("%w: appending a record of controls: %w", ErrWrite, err)
	}
	return nil
}

// ControlRecords reads the newest records by their key, newest first, at most limit.
func (t *Table) ControlRecords(ctx context.Context, limit int) ([]store.ControlRecord, error) {
	rows, err := t.d.DB.QueryContext(ctx, t.d.Q(`SELECT seq, doc FROM control_records ORDER BY seq DESC LIMIT ?`), limit)
	if err != nil {
		return nil, fmt.Errorf("reading the record of controls: %w", err)
	}
	defer func() { _ = rows.Close() }()
	found := []store.ControlRecord{}
	for rows.Next() {
		var record store.ControlRecord
		var seq int64
		var doc string
		if err := rows.Scan(&seq, &doc); err != nil {
			return nil, fmt.Errorf("reading the record of controls: %w", err)
		}
		if err := json.Unmarshal([]byte(doc), &record); err != nil {
			return nil, fmt.Errorf("reading the record of controls: %w", err)
		}
		record.Seq = seq
		found = append(found, record)
	}
	return found, rows.Err()
}

// RefuseDown refuses to take version 10 away while a control is in force or a run is held or queued, since stepping
// down would drop the control that keeps them so.
func RefuseDown(ctx context.Context, tx *sql.Tx, name string) error {
	var action string
	var held int
	err := tx.QueryRowContext(ctx, `SELECT action FROM control_state WHERE id = 1`).Scan(&action)
	if err == nil {
		err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM runs WHERE status IN ('held', 'queued')`).Scan(&held)
	}
	if err != nil {
		return fmt.Errorf("reading the controls of %s: %w", name, err)
	}
	if action != store.ControlNone || held > 0 {
		return fmt.Errorf("%w: the store %s is at %s with %d held or queued runs, and stepping it down would drop the "+
			"control, so it is refused; undo the control and release the runs first", ErrInForce, name, action, held)
	}
	return nil
}

func nanos(at time.Time) int64 {
	if at.IsZero() {
		return 0
	}
	return at.UnixNano()
}
